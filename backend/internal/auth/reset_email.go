package auth

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/mailer"
)

var (
	// ErrResetTokenInvalid covers a link that is unknown, already used or
	// past its expiry. They are one error on purpose: the page must not say
	// which, or a guessed link tells the guesser how close it was.
	ErrResetTokenInvalid = errors.New("this password reset link is not valid")
	// ErrResetRateLimited means too many links were asked for recently. It
	// counts attempts for addresses that have no account too, so answering
	// with it reveals nothing about which addresses exist.
	ErrResetRateLimited = errors.New("too many password reset requests")
	// ErrResetUnavailable means no mail relay is configured.
	ErrResetUnavailable = errors.New("password reset email is not configured")
)

const (
	// ResetLinkLifetime is how long an emailed link works. Long enough for
	// someone to find the message on a phone, short enough that a forwarded
	// or quoted email stops being a key by the end of a lesson.
	ResetLinkLifetime = time.Hour
	// ResetRateWindow is the period the two limits below are counted over.
	ResetRateWindow = time.Hour
	// ResetMaxPerIdentifier bounds requests for one address, phone number or
	// Student ID: enough for a mistyped attempt and a retry, not enough to
	// flood somebody's inbox.
	ResetMaxPerIdentifier = 3
	// ResetMaxPerIP bounds requests from one client, so a script cannot walk
	// a list of addresses. A whole school behind one connection is well
	// inside it, because a reset is rare.
	ResetMaxPerIP = 20
)

// ResetAttempts counts recent requests for the rate limit: distinct requests
// for one identifier, and distinct requests from one client.
type ResetAttempts struct{ ByIdentifier, ByIP int64 }

// ResetRepository stores the reset links and the attempt log. It is separate
// from Repository so that the sign-in path and its test doubles are
// unaffected by a feature that is off unless a relay is configured.
type ResetRepository interface {
	// FindRecoveryCandidates returns every active account that "forgot
	// password" may recover with this identifier, or ErrNotFound when there
	// is none. One phone number can answer with several accounts: siblings
	// of one family may share a guardian's number.
	FindRecoveryCandidates(ctx context.Context, identifier ResetIdentifier) ([]User, error)
	// RecentResetAttempts counts the requests logged for this identifier and
	// from this client since the given time. One request counts once however
	// many links it issued.
	RecentResetAttempts(ctx context.Context, identifierDigest []byte, ip string, since time.Time) (ResetAttempts, error)
	// LogResetAttempt records a request that issued no link, so that an
	// identifier with no account still counts toward the limits.
	LogResetAttempt(ctx context.Context, identifierDigest []byte, ip string, now time.Time) error
	// CreateResetTokens records the links one request issued: one per
	// account, sharing a request group so the limit counts them as a single
	// request.
	CreateResetTokens(ctx context.Context, identifierDigest []byte, ip string, issued []IssuedReset, now time.Time) error
	// ResetTokenUser returns the account a live link belongs to without
	// using the link up.
	ResetTokenUser(ctx context.Context, tokenDigest []byte, now time.Time) (User, error)
	// ConsumeResetToken sets the password through a live link in one
	// transaction: the link and the account's other links are marked used,
	// every session is revoked and the change is audited. It returns the
	// account and how many sessions were signed out.
	ConsumeResetToken(ctx context.Context, tokenDigest []byte, newHash string, now time.Time) (User, int64, error)
	RecoveryRepository
}

// ResetIdentifierKind says which of the three things someone typed into
// "forgot password".
type ResetIdentifierKind string

const (
	// ResetByEmail matches the address an account signs in with and any
	// verified recovery address.
	ResetByEmail ResetIdentifierKind = "email"
	// ResetByPhone matches the number an account signs in with. Several
	// sibling accounts may share one.
	ResetByPhone ResetIdentifierKind = "phone"
	// ResetByLoginID matches a student's sign-in ID (Student ID or
	// admission number).
	ResetByLoginID ResetIdentifierKind = "login_id"
)

// ResetIdentifier is what was typed, in its stored form.
type ResetIdentifier struct {
	Kind  ResetIdentifierKind
	Value string
}

// String is what the rate limit is counted against. The kind is part of it so
// a Student ID that happens to read like a phone number cannot share a
// bucket with the number.
func (i ResetIdentifier) String() string { return string(i.Kind) + ":" + i.Value }

// IssuedReset is one link a request issued.
type IssuedReset struct {
	UserID      string
	TokenDigest []byte
	ExpiresAt   time.Time
}

// ClassifyResetIdentifier reads what someone typed into "forgot password" and
// returns it in the form the lookup uses. An email address, a Bangladeshi
// mobile number and a student sign-in ID are told apart exactly as the
// sign-in page tells them apart, so people can type the same thing in both
// places. Anything that is none of the three is not an identifier.
func ClassifyResetIdentifier(raw string) (ResetIdentifier, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 254 {
		return ResetIdentifier{}, false
	}
	if strings.Contains(trimmed, "@") {
		email, err := NormalizeEmail(trimmed)
		if err != nil {
			return ResetIdentifier{}, false
		}
		return ResetIdentifier{Kind: ResetByEmail, Value: email}, true
	}
	if phone, ok := NormalizePhone(trimmed); ok {
		return ResetIdentifier{Kind: ResetByPhone, Value: phone}, true
	}
	if ValidLoginID(trimmed) {
		return ResetIdentifier{Kind: ResetByLoginID, Value: trimmed}, true
	}
	return ResetIdentifier{}, false
}

// resetMail is everything the service needs to send a link.
type resetMail struct {
	repo ResetRepository
	send mailer.Mailer
	// baseURL is the school's public address; the link is baseURL plus the
	// reset page and the token.
	baseURL string
	// names returns the school's English and Bangla names for the message.
	// A nil hook falls back to the address of the site.
	names  func(context.Context) (string, string)
	logger *slog.Logger
}

// EnablePasswordResetEmail switches on "forgot password". Without it, and so
// without a mail relay, the sign-in page keeps telling people to ask the
// school office and an administrator resets passwords as before.
//
// baseURL must be the school's public address (PUBLIC_BASE_URL): it is what
// the emailed link points at.
func (s *Service) EnablePasswordResetEmail(repo ResetRepository, send mailer.Mailer, baseURL string, names func(context.Context) (string, string), logger *slog.Logger) error {
	if repo == nil || send == nil {
		return errors.New("password reset email needs a store and a mail relay")
	}
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	parsed, err := url.Parse(trimmed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return errors.New("password reset email needs the school's public address, such as https://school.example.edu.bd")
	}
	if logger == nil {
		logger = slog.Default()
	}
	s.reset = &resetMail{repo: repo, send: send, baseURL: trimmed, names: names, logger: logger}
	return nil
}

// PasswordResetEmailEnabled reports whether the sign-in page should offer
// "forgot password".
func (s *Service) PasswordResetEmailEnabled() bool { return s != nil && s.reset != nil }

// identifierDigest identifies what was typed in the attempt log without
// storing it, so the log cannot be mined for the school's addresses, phone
// numbers or Student IDs.
func identifierDigest(identifier ResetIdentifier) []byte {
	sum := sha256.Sum256([]byte(identifier.String()))
	return sum[:]
}

// RequestPasswordReset is the "forgot password" form. It takes an email
// address, a phone number or a Student ID, and answers the same way whatever
// happened: only the mailbox owner learns anything. The mail is handed to the
// relay in the background, so the time the request takes does not say whether
// a message was sent.
//
// A link only ever goes to an address the account can be shown to read: a
// verified recovery address, or the address the account signs in with. An
// account with neither — most students, until they add one — gets nothing,
// and the page says so without saying which case it was.
//
// A phone number may belong to several sibling accounts. Each gets its own
// link, at its own address, and never at a sibling's: one family mailbox
// holding links for three children is fine, because each link names the
// child it belongs to, but sending one child's link to an address only
// another child verified is not.
//
// It returns ErrResetRateLimited when the identifier or the client has asked
// too often, and ErrResetUnavailable when no relay is configured.
func (s *Service) RequestPasswordReset(ctx context.Context, rawIdentifier, ip, language string) error {
	if !s.PasswordResetEmailEnabled() {
		return ErrResetUnavailable
	}
	reset := s.reset
	identifier, ok := ClassifyResetIdentifier(rawIdentifier)
	if !ok {
		// Not an identifier at all: nothing to look up and nothing to count.
		return nil
	}
	now := s.now()
	digest := identifierDigest(identifier)
	attempts, err := reset.repo.RecentResetAttempts(ctx, digest, ip, now.Add(-ResetRateWindow))
	if err != nil {
		return err
	}
	if attempts.ByIdentifier >= ResetMaxPerIdentifier || (ip != "" && attempts.ByIP >= ResetMaxPerIP) {
		return ErrResetRateLimited
	}
	candidates, err := reset.repo.FindRecoveryCandidates(ctx, identifier)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	expires := now.Add(ResetLinkLifetime)
	issued := make([]IssuedReset, 0, len(candidates))
	tokens := make([]string, 0, len(candidates))
	targets := make([]User, 0, len(candidates))
	for _, user := range candidates {
		address := user.RecoveryAddress()
		if address == "" {
			// Nowhere to send: the account has no verified recovery address
			// and no mailbox of its own. Skipped silently, because saying so
			// would say which accounts exist.
			continue
		}
		token, err := randomOpaque()
		if err != nil {
			return err
		}
		tokenDigest, err := hashOpaque(token)
		if err != nil {
			return err
		}
		issued = append(issued, IssuedReset{UserID: user.ID, TokenDigest: tokenDigest, ExpiresAt: expires})
		tokens = append(tokens, token)
		targets = append(targets, user)
	}
	if len(issued) == 0 {
		// Logged without a link, so the next attempt for this identifier is
		// still counted. The caller gets the same answer as a hit.
		return reset.repo.LogResetAttempt(ctx, digest, ip, now)
	}
	if err := reset.repo.CreateResetTokens(ctx, digest, ip, issued, now); err != nil {
		return err
	}
	for i, user := range targets {
		go reset.deliver(user, user.RecoveryAddress(), tokens[i], language, expires)
	}
	return nil
}

// deliver sends the message outside the request. A failure is logged with the
// account id, never the address or the link.
func (r *resetMail) deliver(user User, address, token, language string, expires time.Time) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	nameEN, nameBN := "", ""
	if r.names != nil {
		nameEN, nameBN = r.names(ctx)
	}
	message := resetMessage(resetMailContent{
		SchoolEN: nameEN, SchoolBN: nameBN, Site: r.baseURL,
		To: address, DisplayName: user.DisplayName,
		Link: r.link(token), Language: language, Minutes: int(ResetLinkLifetime / time.Minute),
	})
	if err := r.send.Send(ctx, message); err != nil {
		r.logger.Error("password reset email failed", "user_id", user.ID, "error", err)
		return
	}
	r.logger.Info("password reset email sent", "user_id", user.ID, "expires_at", expires.Format(time.RFC3339))
}

// link is the address in the message. The token travels in the query string
// of the school's own reset page.
func (r *resetMail) link(token string) string {
	return r.baseURL + "/reset-password?token=" + url.QueryEscape(token)
}

// PasswordResetTarget reports whose account a link belongs to, without using
// the link up, so the page can greet the right person before the new password
// is typed.
func (s *Service) PasswordResetTarget(ctx context.Context, token string) (User, error) {
	if !s.PasswordResetEmailEnabled() {
		return User{}, ErrResetUnavailable
	}
	digest, err := hashOpaque(token)
	if err != nil {
		return User{}, ErrResetTokenInvalid
	}
	user, err := s.reset.repo.ResetTokenUser(ctx, digest, s.now())
	if errors.Is(err, ErrNotFound) {
		return User{}, ErrResetTokenInvalid
	}
	return user, err
}

// CompletePasswordReset sets a new password through an emailed link and
// returns how many sessions were signed out. The link works once: using it
// marks it, and the account's other outstanding links, used. Afterwards the
// account's mailbox is told its password changed.
func (s *Service) CompletePasswordReset(ctx context.Context, token, password, language string) (User, int64, error) {
	if !s.PasswordResetEmailEnabled() {
		return User{}, 0, ErrResetUnavailable
	}
	if !utf8.ValidString(password) || len(password) < 12 || len(password) > 72 {
		return User{}, 0, ErrWeakPassword
	}
	digest, err := hashOpaque(token)
	if err != nil {
		return User{}, 0, ErrResetTokenInvalid
	}
	hash, err := HashPassword(password)
	if err != nil {
		return User{}, 0, err
	}
	user, revoked, err := s.reset.repo.ConsumeResetToken(ctx, digest, hash, s.now())
	if errors.Is(err, ErrNotFound) {
		return User{}, 0, ErrResetTokenInvalid
	}
	if err != nil {
		return User{}, 0, err
	}
	// Tell the mailbox the password changed. This is the one message that
	// matters to somebody who did not ask for the change: it is how the
	// owner of a hijacked account finds out, while the thief still has to
	// get past the office to keep it.
	if address := user.RecoveryAddress(); address != "" {
		go s.reset.deliverPasswordChanged(user, address, language, revoked)
	}
	return user, revoked, nil
}

// resetMailContent is what the message is built from.
type resetMailContent struct {
	SchoolEN, SchoolBN string
	Site               string
	To, DisplayName    string
	Link               string
	Language           string
	Minutes            int
}

// school names the school in the reader's language, falling back to the other
// name and then to the site's address.
func (c resetMailContent) school(bangla bool) string {
	order := []string{c.SchoolEN, c.SchoolBN}
	if bangla {
		order = []string{c.SchoolBN, c.SchoolEN}
	}
	for _, name := range order {
		if strings.TrimSpace(name) != "" {
			return name
		}
	}
	if parsed, err := url.Parse(c.Site); err == nil && parsed.Host != "" {
		return parsed.Host
	}
	return c.Site
}

// resetMessage writes the email. It is bilingual, with the reader's own
// language first, because a school's staff and families use both.
func resetMessage(c resetMailContent) mailer.Message {
	bangla := c.Language == "bn"
	en := resetParagraphs{
		subject: fmt.Sprintf("Reset your %s password", c.school(false)),
		greet:   greeting("Hello", c.DisplayName),
		lead:    fmt.Sprintf("Someone asked to reset the password for your %s account. Open the link below to choose a new one.", c.school(false)),
		button:  "Choose a new password",
		expiry:  fmt.Sprintf("The link works once and stops working in %d minutes.", c.Minutes),
		ignore:  "If you did not ask for this, ignore this email. Your password has not changed. If it keeps happening, tell the school office.",
	}
	bn := resetParagraphs{
		subject: fmt.Sprintf("%s-এর পাসওয়ার্ড নতুন করে দিন", c.school(true)),
		greet:   greeting("হ্যালো", c.DisplayName),
		lead:    fmt.Sprintf("আপনার %s অ্যাকাউন্টের পাসওয়ার্ড নতুন করে দেওয়ার অনুরোধ এসেছে। নিচের লিংকে গিয়ে নতুন পাসওয়ার্ড দিন।", c.school(true)),
		button:  "নতুন পাসওয়ার্ড দিন",
		expiry:  fmt.Sprintf("লিংকটি একবারই কাজ করবে এবং %d মিনিট পরে আর কাজ করবে না।", c.Minutes),
		ignore:  "আপনি অনুরোধ না করলে এই ইমেইলটি বাদ দিন; আপনার পাসওয়ার্ড বদলায়নি। বারবার এমন হলে স্কুল অফিসে জানান।",
	}
	first, second := en, bn
	if bangla {
		first, second = bn, en
	}
	return mailer.Message{
		To:      c.To,
		Subject: first.subject,
		Text:    resetText(first, second, c.Link),
		HTML:    resetHTML(first, second, c.Link),
	}
}

type resetParagraphs struct{ subject, greet, lead, button, expiry, ignore string }

func greeting(hello, name string) string {
	if strings.TrimSpace(name) == "" {
		return hello
	}
	return hello + " " + strings.TrimSpace(name)
}

func resetText(first, second resetParagraphs, link string) string {
	var out strings.Builder
	for i, p := range []resetParagraphs{first, second} {
		if i > 0 {
			out.WriteString("\n----------------------------------------\n\n")
		}
		out.WriteString(p.greet + ",\n\n" + p.lead + "\n\n" + link + "\n\n" + p.expiry + "\n\n" + p.ignore + "\n")
	}
	return out.String()
}

func resetHTML(first, second resetParagraphs, link string) string {
	var out strings.Builder
	out.WriteString(`<!doctype html><html><body style="margin:0;background:#f8fafc;font-family:system-ui,-apple-system,'Segoe UI',Roboto,sans-serif;color:#0f172a">`)
	out.WriteString(`<div style="max-width:560px;margin:0 auto;padding:24px">`)
	for i, p := range []resetParagraphs{first, second} {
		if i > 0 {
			out.WriteString(`<hr style="margin:28px 0;border:none;border-top:1px solid #e2e8f0">`)
		}
		out.WriteString(`<p style="margin:0 0 12px;font-size:16px">` + escapeHTML(p.greet) + `,</p>`)
		out.WriteString(`<p style="margin:0 0 20px;font-size:15px;line-height:1.6">` + escapeHTML(p.lead) + `</p>`)
		out.WriteString(`<p style="margin:0 0 20px"><a href="` + escapeHTML(link) + `" style="display:inline-block;padding:12px 20px;border-radius:10px;background:#1d4ed8;color:#ffffff;font-weight:600;font-size:15px;text-decoration:none">` + escapeHTML(p.button) + `</a></p>`)
		out.WriteString(`<p style="margin:0 0 12px;font-size:13px;color:#475569;word-break:break-all">` + escapeHTML(link) + `</p>`)
		out.WriteString(`<p style="margin:0 0 8px;font-size:13px;color:#475569">` + escapeHTML(p.expiry) + `</p>`)
		out.WriteString(`<p style="margin:0;font-size:13px;color:#475569">` + escapeHTML(p.ignore) + `</p>`)
	}
	out.WriteString(`</div></body></html>`)
	return out.String()
}

func escapeHTML(value string) string {
	replacer := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")
	return replacer.Replace(value)
}
