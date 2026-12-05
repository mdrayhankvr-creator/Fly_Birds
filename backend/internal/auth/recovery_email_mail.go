package auth

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/mailer"
)

// The three messages a recovery address involves: proving a new address,
// telling an old address it was replaced, and telling an address that the
// password it recovered has changed.
//
// All three are bilingual with the reader's own language first, like the
// reset link, because a school's staff and families use both. They are built
// from one small block type rather than three hand-written templates, so a
// new message is a few lines of words and no new HTML.

// mailBlock is one message in one language.
type mailBlock struct {
	subject string
	greet   string
	// paragraphs is the body, in order.
	paragraphs []string
	// button and link are the call to action; both empty for a message with
	// nothing to click.
	button, link string
	// code is shown large under the button, for a reader whose mail client
	// swallowed the link.
	code, codeLabel string
	// notes is the small print under everything.
	notes []string
}

// recoveryMessage renders one message in both languages, the reader's first.
func recoveryMessage(to string, first, second mailBlock) mailer.Message {
	return mailer.Message{
		To:      to,
		Subject: first.subject,
		Text:    recoveryText(first, second),
		HTML:    recoveryHTML(first, second),
	}
}

func recoveryText(blocks ...mailBlock) string {
	var out strings.Builder
	for i, b := range blocks {
		if i > 0 {
			out.WriteString("\n----------------------------------------\n\n")
		}
		out.WriteString(b.greet + ",\n\n")
		for _, p := range b.paragraphs {
			out.WriteString(p + "\n\n")
		}
		if b.link != "" {
			out.WriteString(b.link + "\n\n")
		}
		if b.code != "" {
			out.WriteString(b.codeLabel + " " + b.code + "\n\n")
		}
		for _, n := range b.notes {
			out.WriteString(n + "\n")
		}
	}
	return out.String()
}

func recoveryHTML(blocks ...mailBlock) string {
	var out strings.Builder
	out.WriteString(`<!doctype html><html><body style="margin:0;background:#f8fafc;font-family:system-ui,-apple-system,'Segoe UI',Roboto,sans-serif;color:#0f172a">`)
	out.WriteString(`<div style="max-width:560px;margin:0 auto;padding:24px">`)
	for i, b := range blocks {
		if i > 0 {
			out.WriteString(`<hr style="margin:28px 0;border:none;border-top:1px solid #e2e8f0">`)
		}
		out.WriteString(`<p style="margin:0 0 12px;font-size:16px">` + escapeHTML(b.greet) + `,</p>`)
		for _, p := range b.paragraphs {
			out.WriteString(`<p style="margin:0 0 16px;font-size:15px;line-height:1.6">` + escapeHTML(p) + `</p>`)
		}
		if b.link != "" {
			out.WriteString(`<p style="margin:0 0 16px"><a href="` + escapeHTML(b.link) + `" style="display:inline-block;padding:12px 20px;border-radius:10px;background:#1d4ed8;color:#ffffff;font-weight:600;font-size:15px;text-decoration:none">` + escapeHTML(b.button) + `</a></p>`)
			out.WriteString(`<p style="margin:0 0 16px;font-size:13px;color:#475569;word-break:break-all">` + escapeHTML(b.link) + `</p>`)
		}
		if b.code != "" {
			out.WriteString(`<p style="margin:0 0 6px;font-size:13px;color:#475569">` + escapeHTML(b.codeLabel) + `</p>`)
			out.WriteString(`<p style="margin:0 0 16px;font-size:28px;font-weight:700;letter-spacing:6px;font-family:ui-monospace,SFMono-Regular,Menlo,monospace">` + escapeHTML(b.code) + `</p>`)
		}
		for _, n := range b.notes {
			out.WriteString(`<p style="margin:0 0 8px;font-size:13px;color:#475569">` + escapeHTML(n) + `</p>`)
		}
	}
	out.WriteString(`</div></body></html>`)
	return out.String()
}

// verifyLink is the address in the verification message: the school's own
// page with the token in the query string, the same shape as the reset link.
func (r *resetMail) verifyLink(token string) string {
	return r.baseURL + "/verify-email?token=" + url.QueryEscape(token)
}

// schoolNames reads the school's two names when the message is sent, so a
// renamed school does not keep sending the old name.
func (r *resetMail) schoolNames(ctx context.Context) (string, string) {
	if r.names == nil {
		return "", ""
	}
	return r.names(ctx)
}

// deliverVerification sends the link and the code that prove a new recovery
// address. A failure is logged with the account id, never the address.
func (r *resetMail) deliverVerification(user User, address, token, code, language string, expires time.Time) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	nameEN, nameBN := r.schoolNames(ctx)
	content := resetMailContent{SchoolEN: nameEN, SchoolBN: nameBN, Site: r.baseURL}
	minutes := int(RecoveryVerificationLifetime / time.Minute)
	link := r.verifyLink(token)
	en := mailBlock{
		subject: fmt.Sprintf("Confirm this email for your %s account", content.school(false)),
		greet:   greeting("Hello", user.DisplayName),
		paragraphs: []string{
			fmt.Sprintf("This address was added to your %s account so that you can reset your own password if you ever forget it.", content.school(false)),
			"Confirm it by opening the link below. Until you do, it cannot be used to reset anything.",
		},
		button: "Confirm this email", link: link,
		code: code, codeLabel: "Or type this code on the page where you added the address:",
		notes: []string{
			fmt.Sprintf("The link and the code work once and stop working in %d minutes.", minutes),
			"If you did not add this address, ignore this email. Nothing on the account has changed, and this address will not be used.",
		},
	}
	bn := mailBlock{
		subject: fmt.Sprintf("%s অ্যাকাউন্টের জন্য এই ইমেইলটি নিশ্চিত করুন", content.school(true)),
		greet:   greeting("হ্যালো", user.DisplayName),
		paragraphs: []string{
			fmt.Sprintf("আপনার %s অ্যাকাউন্টে এই ইমেইল ঠিকানাটি যোগ করা হয়েছে, যাতে পাসওয়ার্ড ভুলে গেলে আপনি নিজেই নতুন পাসওয়ার্ড দিতে পারেন।", content.school(true)),
			"নিচের লিংকটি খুলে ঠিকানাটি নিশ্চিত করুন। নিশ্চিত না করা পর্যন্ত এটি দিয়ে পাসওয়ার্ড নতুন করা যাবে না।",
		},
		button: "ইমেইলটি নিশ্চিত করুন", link: link,
		code: code, codeLabel: "অথবা যে পাতায় ঠিকানাটি যোগ করেছেন, সেখানে এই কোডটি লিখুন:",
		notes: []string{
			fmt.Sprintf("লিংক ও কোড একবারই কাজ করবে এবং %d মিনিট পরে আর কাজ করবে না।", minutes),
			"আপনি এই ঠিকানাটি যোগ না করলে ইমেইলটি বাদ দিন। অ্যাকাউন্টে কিছু বদলায়নি এবং এই ঠিকানা ব্যবহার করা হবে না।",
		},
	}
	first, second := en, bn
	if language == "bn" {
		first, second = bn, en
	}
	if err := r.send.Send(ctx, recoveryMessage(address, first, second)); err != nil {
		r.logger.Error("recovery email verification failed", "user_id", user.ID, "error", err)
		return
	}
	r.logger.Info("recovery email verification sent", "user_id", user.ID, "expires_at", expires.UTC().Format(time.RFC3339))
}

// deliverRecoveryChanged tells the address that was on the account that it is
// no longer the one. This is what the real owner sees if somebody else moved
// the recovery address to a mailbox of their own.
func (r *resetMail) deliverRecoveryChanged(user User, oldAddress, newAddress, language string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	nameEN, nameBN := r.schoolNames(ctx)
	content := resetMailContent{SchoolEN: nameEN, SchoolBN: nameBN, Site: r.baseURL}
	// The new address is shown with its mailbox name hidden, so this message
	// does not hand a family's address to whoever reads the old mailbox, and
	// still shows the owner enough to tell whether they recognise it.
	masked := MaskEmail(newAddress)
	en := mailBlock{
		subject: fmt.Sprintf("The recovery email on your %s account was changed", content.school(false)),
		greet:   greeting("Hello", user.DisplayName),
		paragraphs: []string{
			fmt.Sprintf("This address is no longer the recovery email for your %s account. It was changed to %s.", content.school(false), masked),
			"Password reset links will go to the new address from now on, once it has been confirmed.",
		},
		notes: []string{
			"If you made this change, nothing more is needed.",
			"If you did not, tell the school office straight away: whoever made it knew the account's password.",
		},
	}
	bn := mailBlock{
		subject: fmt.Sprintf("%s অ্যাকাউন্টের রিকভারি ইমেইল বদলে গেছে", content.school(true)),
		greet:   greeting("হ্যালো", user.DisplayName),
		paragraphs: []string{
			fmt.Sprintf("এই ঠিকানাটি আর আপনার %s অ্যাকাউন্টের রিকভারি ইমেইল নয়। এটি বদলে %s করা হয়েছে।", content.school(true), masked),
			"নতুন ঠিকানাটি নিশ্চিত হয়ে গেলে এখন থেকে পাসওয়ার্ডের লিংক সেখানেই যাবে।",
		},
		notes: []string{
			"পরিবর্তনটি আপনি করলে আর কিছু করার নেই।",
			"আপনি না করলে এখনই স্কুল অফিসে জানান: যে করেছে, সে অ্যাকাউন্টের পাসওয়ার্ড জানত।",
		},
	}
	first, second := en, bn
	if language == "bn" {
		first, second = bn, en
	}
	if err := r.send.Send(ctx, recoveryMessage(oldAddress, first, second)); err != nil {
		r.logger.Error("recovery email change notice failed", "user_id", user.ID, "error", err)
		return
	}
	r.logger.Info("recovery email change notice sent", "user_id", user.ID)
}

// deliverPasswordChanged tells the mailbox that the account's password has
// just been set through a reset link. It is the only warning the owner of a
// hijacked account gets, so it says what to do rather than only what happened.
func (r *resetMail) deliverPasswordChanged(user User, address, language string, revoked int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	nameEN, nameBN := r.schoolNames(ctx)
	content := resetMailContent{SchoolEN: nameEN, SchoolBN: nameBN, Site: r.baseURL}
	en := mailBlock{
		subject: fmt.Sprintf("Your %s password was changed", content.school(false)),
		greet:   greeting("Hello", user.DisplayName),
		paragraphs: []string{
			fmt.Sprintf("The password for your %s account has just been set using a reset link.", content.school(false)),
			"Every device that was signed in has been signed out, so sign in again with the new password.",
		},
		notes: []string{
			"If this was you, nothing more is needed.",
			"If it was not, tell the school office straight away so they can take the account back.",
		},
	}
	bn := mailBlock{
		subject: fmt.Sprintf("%s-এর পাসওয়ার্ড বদলে গেছে", content.school(true)),
		greet:   greeting("হ্যালো", user.DisplayName),
		paragraphs: []string{
			fmt.Sprintf("রিসেট লিংক দিয়ে আপনার %s অ্যাকাউন্টের পাসওয়ার্ড এইমাত্র নতুন করে দেওয়া হয়েছে।", content.school(true)),
			"সাইন ইন করা সব ডিভাইস থেকে সাইন আউট করা হয়েছে, তাই নতুন পাসওয়ার্ড দিয়ে আবার সাইন ইন করুন।",
		},
		notes: []string{
			"এটি আপনি করলে আর কিছু করার নেই।",
			"আপনি না করলে এখনই স্কুল অফিসে জানান, যাতে তারা অ্যাকাউন্টটি ফিরিয়ে দিতে পারে।",
		},
	}
	first, second := en, bn
	if language == "bn" {
		first, second = bn, en
	}
	if err := r.send.Send(ctx, recoveryMessage(address, first, second)); err != nil {
		r.logger.Error("password change notice failed", "user_id", user.ID, "error", err)
		return
	}
	r.logger.Info("password change notice sent", "user_id", user.ID, "sessions_revoked", revoked)
}

// MaskEmail hides most of the mailbox name but keeps the domain and enough of
// the start to be recognised: rayhan@gmail.com becomes r•••••@gmail.com. It
// is what a page or a message shows when the reader may not be the owner of
// the address — the confirmation page, which anyone holding the link reaches,
// and the notice to a replaced address.
func MaskEmail(address string) string {
	at := strings.LastIndex(address, "@")
	if at < 1 {
		return address
	}
	local, domain := address[:at], address[at:]
	keep := 1
	if len(local) > 4 {
		keep = 2
	}
	return local[:keep] + strings.Repeat("•", 5) + domain
}
