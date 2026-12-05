package auth

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/mailer"
	"gorm.io/gorm"
)

// The recovery email on an account, and "forgot password" by any identifier.
//
// Most of this runs against PostgreSQL because every rule worth testing here
// lives in a transaction or a constraint: single use, expiry, the guess
// limit, and the rule the whole feature rests on — that an address the
// account has not proved it reads receives nothing.

// recoveryStartPassword is the password newResetFixture's account starts with.
const recoveryStartPassword = "OriginalPassword!123"

// recoveryFixture is a reset fixture with the helpers this feature needs.
type recoveryFixture struct{ *resetFixture }

func newRecoveryFixture(t *testing.T, ctx context.Context, db *gorm.DB) *recoveryFixture {
	t.Helper()
	f := &recoveryFixture{resetFixture: newResetFixture(t, ctx, db)}
	t.Cleanup(func() {
		_ = db.Exec("DELETE FROM recovery_email_verifications WHERE user_id = ?", f.user.ID).Error
	})
	return f
}

// suffix is a short string unique to this fixture, for building addresses and
// sign-in IDs that no other run shares.
func (f *recoveryFixture) suffix() string {
	return strings.ToLower(strings.TrimPrefix(f.ip, "2001:db8::"))
}

// add puts an address on the fixture's own account through the service, the
// way the settings form does, and returns the link's token and the 6-digit
// code from the message that went out.
func (f *recoveryFixture) add(t *testing.T, ctx context.Context, address, password string) (string, string) {
	t.Helper()
	if _, err := f.service.SetRecoveryEmail(ctx, f.user.ID, address, password, f.ip, "en"); err != nil {
		t.Fatalf("add the recovery address %q: %v", address, err)
	}
	message := f.mail.nextTo(t, address)
	return verifyToken(t, message), messageCode(t, message)
}

// nextTo waits for the next message addressed to one mailbox, discarding
// anything addressed elsewhere. Replacing a confirmed address sends two
// messages at once — the confirmation to the new mailbox and a notice to the
// old one — and they do not arrive in a fixed order.
func (m *captureMailer) nextTo(t *testing.T, address string) mailer.Message {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case message := <-m.sent:
			if message.To == address {
				return message
			}
		case <-deadline:
			t.Fatalf("no message was sent to %q", address)
			return mailer.Message{}
		}
	}
}

// verifyToken pulls the token out of the confirmation link in the message.
func verifyToken(t *testing.T, message mailer.Message) string {
	t.Helper()
	marker := "/verify-email?token="
	index := strings.Index(message.Text, marker)
	if index < 0 {
		t.Fatalf("no confirmation link in the message: %q", message.Text)
	}
	raw := message.Text[index+len(marker):]
	if cut := strings.IndexAny(raw, " \r\n"); cut >= 0 {
		raw = raw[:cut]
	}
	token, err := url.QueryUnescape(raw)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

// messageCode finds the six-digit fallback code in the message body: the
// first run of exactly six digits, which is the code in every message this
// package writes.
func messageCode(t *testing.T, message mailer.Message) string {
	t.Helper()
	text := message.Text
	for i := 0; i < len(text); i++ {
		if text[i] < '0' || text[i] > '9' {
			continue
		}
		j := i
		for j < len(text) && text[j] >= '0' && text[j] <= '9' {
			j++
		}
		if j-i == recoveryCodeDigits {
			return text[i:j]
		}
		i = j
	}
	t.Fatalf("no 6-digit code in the message: %q", text)
	return ""
}

// nextCode is a code that is certainly not the one given.
func nextCode(code string) string {
	value, err := strconv.Atoi(code)
	if err != nil {
		return "000000"
	}
	other := strconv.Itoa((value + 1) % 1000000)
	return strings.Repeat("0", recoveryCodeDigits-len(other)) + other
}

// phoneFor makes a Bangladeshi mobile number unique to this test run, so
// repeated runs against the same database never share a sibling group or a
// rate-limit bucket.
func phoneFor(t *testing.T) string {
	t.Helper()
	random, err := randomOpaque()
	if err != nil {
		t.Fatal(err)
	}
	var digits strings.Builder
	for _, r := range random {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
		if digits.Len() == 8 {
			break
		}
	}
	for digits.Len() < 8 {
		digits.WriteString("7")
	}
	return "+88017" + digits.String()
}

// state reads back what the account's own settings page would show.
func (f *recoveryFixture) state(t *testing.T, ctx context.Context) RecoveryState {
	t.Helper()
	state, err := f.service.RecoveryEmailState(ctx, f.user.ID)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

// student makes a student login with a sign-in ID and, optionally, a login
// phone, and cleans it up afterwards. A student login has the placeholder
// address and so no mailbox of its own, which is the case this feature is for.
func (f *recoveryFixture) student(t *testing.T, ctx context.Context, loginID, phone string) User {
	t.Helper()
	placeholder, err := PlaceholderEmail()
	if err != nil {
		t.Fatal(err)
	}
	user, err := f.service.BootstrapUser(ctx, placeholder, recoveryStartPassword, "student")
	if err != nil {
		t.Fatal(err)
	}
	updates := map[string]any{"login_id": loginID, "display_name": "Student " + loginID}
	if phone != "" {
		updates["login_phone"] = phone
	}
	if err := f.db.Model(&User{}).Where("id = ?", user.ID).Updates(updates).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = f.db.Exec("DELETE FROM recovery_email_verifications WHERE user_id = ?", user.ID).Error
		_ = f.db.Exec("DELETE FROM password_reset_requests WHERE user_id = ?", user.ID).Error
		_ = f.db.Exec("DELETE FROM audit_events WHERE target_id = ?", user.ID).Error
		_ = f.db.Where("id = ?", user.ID).Delete(&User{}).Error
	})
	user.LoginID = &loginID
	user.DisplayName = "Student " + loginID
	if phone != "" {
		user.LoginPhone = &phone
	}
	return user
}

// addFor puts an address on another account and returns its link token and
// code. It goes through the repository rather than the service, because these
// tests are about what the reset path does with the address, not about the
// settings form, and a student's password is not the point here.
func (f *recoveryFixture) addFor(t *testing.T, ctx context.Context, user User, address string) (string, string) {
	t.Helper()
	token, err := randomOpaque()
	if err != nil {
		t.Fatal(err)
	}
	digest, err := hashOpaque(token)
	if err != nil {
		t.Fatal(err)
	}
	code, err := recoveryCode()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.repo.StartRecoveryVerification(ctx, user.ID, address, digest, codeDigest(code), f.ip, f.now, f.now.Add(RecoveryVerificationLifetime)); err != nil {
		t.Fatal(err)
	}
	return token, code
}

// TestPostgresRecoveryEmailVerification is the happy path and the two rules
// that make an address worth anything: the link works once, and until it
// comes back the address receives nothing. It also checks that the message
// carries both languages and the code, since a reader whose mail client
// swallows links has nothing else to go on.
func TestPostgresRecoveryEmailVerification(t *testing.T) {
	ctx, db := openResetDB(t)
	f := newRecoveryFixture(t, ctx, db)

	address := "family." + f.suffix() + "@gmail.test"
	if _, err := f.service.SetRecoveryEmail(ctx, f.user.ID, address, recoveryStartPassword, f.ip, "bn"); err != nil {
		t.Fatalf("add a recovery address: %v", err)
	}
	message := f.mail.next(t)
	for _, needle := range []string{"This address was added to your", "ঠিকানাটি নিশ্চিত করুন", "30 minutes", "/verify-email?token="} {
		if !strings.Contains(message.Text, needle) {
			t.Errorf("the confirmation message does not carry %q", needle)
		}
	}
	for _, needle := range []string{"/verify-email?token=", "Confirm this email", "ইমেইলটি নিশ্চিত করুন"} {
		if !strings.Contains(message.HTML, needle) {
			t.Errorf("the HTML body does not carry %q", needle)
		}
	}
	token, code := verifyToken(t, message), messageCode(t, message)

	// Until the link comes back the address is on the account but worth
	// nothing, and that is what the settings page must show.
	before := f.state(t, ctx)
	if before.Email != address || before.Verified || before.PendingExpiresAt == nil {
		t.Fatalf("an unconfirmed address reads back as %+v", before)
	}

	// Checking the link does not use it up.
	user, pending, err := f.service.RecoveryVerificationTarget(ctx, token)
	if err != nil {
		t.Fatalf("check the confirmation link: %v", err)
	}
	if user.ID != f.user.ID || pending != address {
		t.Fatalf("the link names %s / %q", user.ID, pending)
	}

	if _, confirmed, err := f.service.VerifyRecoveryEmail(ctx, token); err != nil || confirmed != address {
		t.Fatalf("confirm by link: %q %v", confirmed, err)
	}
	after := f.state(t, ctx)
	if !after.Verified || after.Email != address || after.PendingExpiresAt != nil {
		t.Fatalf("a confirmed address reads back as %+v", after)
	}
	var events int64
	db.Table("audit_events").Where("target_id = ? AND action = ?", f.user.ID, "user.recovery_email_verified").Count(&events)
	if events != 1 {
		t.Fatalf("confirming recorded %d audit events", events)
	}

	// The link works once, and so does the code that came with it: they are
	// two ways to spend one confirmation, not two confirmations.
	if _, _, err := f.service.VerifyRecoveryEmail(ctx, token); !errors.Is(err, ErrRecoveryVerificationInvalid) {
		t.Fatalf("the link worked a second time: %v", err)
	}
	if _, _, err := f.service.VerifyRecoveryEmailByCode(ctx, f.user.ID, code); !errors.Is(err, ErrRecoveryVerificationInvalid) {
		t.Fatalf("the code still worked after the link was used: %v", err)
	}
	// A token that was never issued answers the same error, so a guess
	// learns nothing from the answer.
	if _, _, err := f.service.VerifyRecoveryEmail(ctx, "never-issued-token"); !errors.Is(err, ErrRecoveryVerificationInvalid) {
		t.Fatalf("an unknown token answered %v", err)
	}
	f.mail.silent(t)
}

// TestPostgresRecoveryEmailCodeFallback confirms the address with the typed
// code instead of the link, and checks that guesses run out.
func TestPostgresRecoveryEmailCodeFallback(t *testing.T) {
	ctx, db := openResetDB(t)
	f := newRecoveryFixture(t, ctx, db)

	address := "code." + f.suffix() + "@gmail.test"
	_, code := f.add(t, ctx, address, recoveryStartPassword)

	// People type the code with a space or a dash in it; it is the same code.
	spaced := code[:3] + " " + code[3:]
	if _, confirmed, err := f.service.VerifyRecoveryEmailByCode(ctx, f.user.ID, spaced); err != nil || confirmed != address {
		t.Fatalf("confirm by code: %q %v", confirmed, err)
	}
	if !f.state(t, ctx).Verified {
		t.Fatal("the code did not confirm the address")
	}

	// A fresh confirmation, to spend its guesses on wrong codes.
	second := "codetwo." + f.suffix() + "@gmail.test"
	_, right := f.add(t, ctx, second, recoveryStartPassword)
	wrong := nextCode(right)
	for i := 0; i < RecoveryCodeMaxAttempts; i++ {
		if _, _, err := f.service.VerifyRecoveryEmailByCode(ctx, f.user.ID, wrong); !errors.Is(err, ErrRecoveryVerificationInvalid) {
			t.Fatalf("guess %d answered %v", i+1, err)
		}
	}
	// The guesses are gone, so even the right code is refused: the person
	// asks for a new message rather than carrying on guessing.
	if _, _, err := f.service.VerifyRecoveryEmailByCode(ctx, f.user.ID, right); !errors.Is(err, ErrRecoveryVerificationInvalid) {
		t.Fatalf("the right code still worked after %d wrong guesses: %v", RecoveryCodeMaxAttempts, err)
	}
	if f.state(t, ctx).Verified {
		t.Fatal("guessing confirmed the address")
	}
}

// TestPostgresRecoveryEmailExpiry: the link and the code stop working half an
// hour after the message was sent.
func TestPostgresRecoveryEmailExpiry(t *testing.T) {
	ctx, db := openResetDB(t)
	f := newRecoveryFixture(t, ctx, db)

	address := "expiring." + f.suffix() + "@gmail.test"
	token, code := f.add(t, ctx, address, recoveryStartPassword)

	f.now = f.now.Add(RecoveryVerificationLifetime - time.Minute)
	if _, _, err := f.service.RecoveryVerificationTarget(ctx, token); err != nil {
		t.Fatalf("a minute before expiry the link should still work: %v", err)
	}
	f.now = f.now.Add(2 * time.Minute)
	if _, _, err := f.service.RecoveryVerificationTarget(ctx, token); !errors.Is(err, ErrRecoveryVerificationInvalid) {
		t.Fatalf("an expired link was accepted: %v", err)
	}
	if _, _, err := f.service.VerifyRecoveryEmail(ctx, token); !errors.Is(err, ErrRecoveryVerificationInvalid) {
		t.Fatalf("an expired link confirmed an address: %v", err)
	}
	if _, _, err := f.service.VerifyRecoveryEmailByCode(ctx, f.user.ID, code); !errors.Is(err, ErrRecoveryVerificationInvalid) {
		t.Fatalf("an expired code confirmed an address: %v", err)
	}
	// Nothing outstanding is reported once it has expired, so the page does
	// not promise a message that can no longer be used.
	if state := f.state(t, ctx); state.Verified || state.PendingExpiresAt != nil {
		t.Fatalf("an expired confirmation reads back as %+v", state)
	}
	// And the address, still unconfirmed, receives no reset link.
	if err := f.service.RequestPasswordReset(ctx, address, f.ip, "en"); err != nil {
		t.Fatal(err)
	}
	f.mail.silent(t)
}

// TestPostgresRecoveryEmailNeedsPassword: adding or changing the address needs
// the account's current password, and replacing a confirmed one tells the old
// mailbox and drops the confirmation.
func TestPostgresRecoveryEmailNeedsPassword(t *testing.T) {
	ctx, db := openResetDB(t)
	f := newRecoveryFixture(t, ctx, db)

	first := "first." + f.suffix() + "@gmail.test"
	if _, err := f.service.SetRecoveryEmail(ctx, f.user.ID, first, "NotThePassword!999", f.ip, "en"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("a wrong password added an address: %v", err)
	}
	f.mail.silent(t)
	if state := f.state(t, ctx); state.Email != "" {
		t.Fatalf("a refused attempt left %q on the account", state.Email)
	}

	token, _ := f.add(t, ctx, first, recoveryStartPassword)
	if _, _, err := f.service.VerifyRecoveryEmail(ctx, token); err != nil {
		t.Fatal(err)
	}

	// Changing a confirmed address also needs the password.
	second := "second." + f.suffix() + "@gmail.test"
	if _, err := f.service.SetRecoveryEmail(ctx, f.user.ID, second, "StillNotIt!98765", f.ip, "en"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("a wrong password changed a confirmed address: %v", err)
	}
	if state := f.state(t, ctx); state.Email != first || !state.Verified {
		t.Fatalf("a refused change left %+v", state)
	}

	// Re-adding the address already confirmed is refused rather than
	// quietly unconfirming it and sending another message.
	if _, err := f.service.SetRecoveryEmail(ctx, f.user.ID, first, recoveryStartPassword, f.ip, "en"); !errors.Is(err, ErrRecoveryEmailSame) {
		t.Fatalf("re-adding the confirmed address answered %v", err)
	}
	f.mail.silent(t)

	// A real change: the new address is unconfirmed, the old one is told,
	// and the old link is dead.
	if _, err := f.service.SetRecoveryEmail(ctx, f.user.ID, second, recoveryStartPassword, f.ip, "en"); err != nil {
		t.Fatalf("change the address: %v", err)
	}
	// Two messages go out, in no fixed order: the confirmation to the new
	// address and the notice to the old one.
	subjects := map[string]string{}
	for i := 0; i < 2; i++ {
		message := f.mail.next(t)
		subjects[message.To] = message.Subject
	}
	if _, ok := subjects[second]; !ok {
		t.Errorf("the new address %q was not sent a confirmation (%v)", second, subjects)
	}
	if subject, ok := subjects[first]; !ok {
		t.Errorf("the replaced address %q was not told (%v)", first, subjects)
	} else if !strings.Contains(subject, "recovery email") {
		t.Errorf("the notice to the old address reads %q", subject)
	}
	if state := f.state(t, ctx); state.Email != second || state.Verified {
		t.Fatalf("after a change the state is %+v", state)
	}
	if _, _, err := f.service.VerifyRecoveryEmail(ctx, token); !errors.Is(err, ErrRecoveryVerificationInvalid) {
		t.Fatalf("the old confirmation link still worked: %v", err)
	}
	// The replaced address stops recovering the account at once, without
	// waiting for the new one to be confirmed.
	if err := f.service.RequestPasswordReset(ctx, first, f.ip, "en"); err != nil {
		t.Fatal(err)
	}
	f.mail.silent(t)

	// An address nobody can send to is not an address.
	for _, bad := range []string{"", "not-an-address", "nobody@", "student-abc@" + PlaceholderDomain} {
		if _, err := f.service.SetRecoveryEmail(ctx, f.user.ID, bad, recoveryStartPassword, f.ip, "en"); !errors.Is(err, ErrRecoveryEmailInvalid) {
			t.Errorf("%q was accepted as an address: %v", bad, err)
		}
	}
}

// TestPostgresRecoveryEmailSendLimit: one account cannot use the school's
// relay to post at somebody.
func TestPostgresRecoveryEmailSendLimit(t *testing.T) {
	ctx, db := openResetDB(t)
	f := newRecoveryFixture(t, ctx, db)

	for i := 0; i < RecoveryVerificationMaxPerHour; i++ {
		address := "limit" + strconv.Itoa(i) + "." + f.suffix() + "@gmail.test"
		if _, err := f.service.SetRecoveryEmail(ctx, f.user.ID, address, recoveryStartPassword, f.ip, "en"); err != nil {
			t.Fatalf("attempt %d: %v", i+1, err)
		}
		f.mail.next(t)
	}
	if _, err := f.service.SetRecoveryEmail(ctx, f.user.ID, "over."+f.suffix()+"@gmail.test", recoveryStartPassword, f.ip, "en"); !errors.Is(err, ErrRecoveryEmailRateLimited) {
		t.Fatalf("confirmation email %d was allowed: %v", RecoveryVerificationMaxPerHour+1, err)
	}
	f.mail.silent(t)
	// An hour later the account can try again.
	f.now = f.now.Add(RecoveryVerificationWindow + time.Minute)
	if _, err := f.service.SetRecoveryEmail(ctx, f.user.ID, "later."+f.suffix()+"@gmail.test", recoveryStartPassword, f.ip, "en"); err != nil {
		t.Fatalf("an hour later the limit should have lifted: %v", err)
	}
	f.mail.next(t)
}

// TestPostgresResetUnverifiedRecoveryEmail is the rule the whole feature
// rests on: an address the account has not proved it reads receives nothing.
// A mistyped address that still worked would hand accounts to strangers.
func TestPostgresResetUnverifiedRecoveryEmail(t *testing.T) {
	ctx, db := openResetDB(t)
	f := newRecoveryFixture(t, ctx, db)

	// A student login: a sign-in ID, a placeholder address, no mailbox.
	loginID := "S-" + strings.ToUpper(f.suffix()[:8])
	student := f.student(t, ctx, loginID, "")
	unverified := "unverified." + f.suffix() + "@gmail.test"
	token, _ := f.addFor(t, ctx, student, unverified)

	// Asked for by the address itself, and by the Student ID: neither sends
	// anything while the address is unconfirmed, and both answer as a hit.
	for _, identifier := range []string{unverified, loginID} {
		if err := f.service.RequestPasswordReset(ctx, identifier, f.ip, "en"); err != nil {
			t.Fatalf("forgot password for %q: %v", identifier, err)
		}
		f.mail.silent(t)
	}
	// And no link was issued behind the scenes either.
	var links int64
	db.Model(&ResetRequest{}).Where("user_id = ? AND token_sha256 IS NOT NULL", student.ID).Count(&links)
	if links != 0 {
		t.Fatalf("%d links were issued for an account with no confirmed address", links)
	}

	// Once the address is confirmed, the same Student ID works.
	if _, _, err := f.service.VerifyRecoveryEmail(ctx, token); err != nil {
		t.Fatal(err)
	}
	if err := f.service.RequestPasswordReset(ctx, loginID, f.ip, "en"); err != nil {
		t.Fatal(err)
	}
	message := f.mail.next(t)
	if message.To != unverified {
		t.Fatalf("the link went to %q, not to the confirmed address", message.To)
	}
	reset := linkToken(t, message)
	user, _, err := f.service.CompletePasswordReset(ctx, reset, "StudentChosenPassword!26", "en")
	if err != nil {
		t.Fatalf("set the password through the link: %v", err)
	}
	if user.ID != student.ID {
		t.Fatalf("the link set the password of %s, not %s", user.ID, student.ID)
	}
	// The account is told its password changed, at the address that
	// recovered it.
	notice := f.mail.next(t)
	if notice.To != unverified || !strings.Contains(notice.Subject, "password was changed") {
		t.Fatalf("the password-change notice was %q to %q", notice.Subject, notice.To)
	}
	// The student signs in with the password they chose.
	if _, err := f.service.Login(ctx, loginID, "StudentChosenPassword!26"); err != nil {
		t.Fatalf("the student could not sign in with the new password: %v", err)
	}
}

// TestPostgresResetBySharedPhone is the sibling case. One guardian's number
// is on several children's accounts; a reset asked for by that number sends
// each child its own link, to that child's own confirmed address and never to
// a sibling's, and the whole thing counts as one request against the limit.
func TestPostgresResetBySharedPhone(t *testing.T) {
	ctx, db := openResetDB(t)
	f := newRecoveryFixture(t, ctx, db)

	phone := phoneFor(t)
	short := f.suffix()[:8]
	// Two children share one family mailbox, the third has its own, and the
	// fourth never confirmed anything.
	shared := "family." + short + "@gmail.test"
	own := "eldest." + short + "@gmail.test"
	children := []string{shared, shared, own}
	for i, address := range children {
		student := f.student(t, ctx, "S"+short+"-"+strconv.Itoa(i+1), phone)
		token, _ := f.addFor(t, ctx, student, address)
		if _, _, err := f.service.VerifyRecoveryEmail(ctx, token); err != nil {
			t.Fatal(err)
		}
	}
	noAddress := f.student(t, ctx, "S"+short+"-4", phone)

	if err := f.service.RequestPasswordReset(ctx, phone, f.ip, "en"); err != nil {
		t.Fatalf("forgot password by phone: %v", err)
	}
	// Three links, to the three confirmed addresses; the family mailbox gets
	// two, one per child.
	addresses := map[string]int{}
	for range children {
		addresses[f.mail.next(t).To]++
	}
	f.mail.silent(t)
	if addresses[shared] != 2 || addresses[own] != 1 {
		t.Fatalf("the links went to %v", addresses)
	}
	// The child with nothing confirmed got nothing, and no link was issued
	// for it: a sibling's mailbox is not its mailbox.
	var stray int64
	db.Model(&ResetRequest{}).Where("user_id = ? AND token_sha256 IS NOT NULL", noAddress.ID).Count(&stray)
	if stray != 0 {
		t.Fatalf("%d links were issued for the child with no confirmed address", stray)
	}
	// One request, not three: a family of three must not be refused on its
	// first try by a limit meant to stop flooding one inbox.
	digest := identifierDigest(ResetIdentifier{Kind: ResetByPhone, Value: phone})
	var groups int64
	db.Model(&ResetRequest{}).Distinct("request_group").Where("identifier_sha256 = ?", digest).Count(&groups)
	if groups != 1 {
		t.Fatalf("one request counted as %d against the limit", groups)
	}
	// Which also means the family can still ask twice more, and no more.
	for i := 0; i < ResetMaxPerIdentifier-1; i++ {
		if err := f.service.RequestPasswordReset(ctx, phone, f.ip, "en"); err != nil {
			t.Fatalf("request %d by the shared number: %v", i+2, err)
		}
		for range children {
			f.mail.next(t)
		}
	}
	if err := f.service.RequestPasswordReset(ctx, phone, f.ip, "en"); !errors.Is(err, ErrResetRateLimited) {
		t.Fatalf("request %d by one number was allowed: %v", ResetMaxPerIdentifier+1, err)
	}
}

// TestResetIdentifierKinds: the three things someone may type are told apart
// the way the sign-in page tells them apart, so people can type the same
// thing in both places.
func TestResetIdentifierKinds(t *testing.T) {
	for _, c := range []struct {
		raw  string
		kind ResetIdentifierKind
		want string
	}{
		{"Rumi@Example.TEST", ResetByEmail, "rumi@example.test"},
		{" 01711-000000 ", ResetByPhone, "+8801711000000"},
		{"+880 1811 234567", ResetByPhone, "+8801811234567"},
		{"০১৯১১২২৩৩৪৪", ResetByPhone, "+8801911223344"},
		{"2026-0147", ResetByLoginID, "2026-0147"},
		{"1711000000", ResetByLoginID, "1711000000"},
	} {
		got, ok := ClassifyResetIdentifier(c.raw)
		if !ok || got.Kind != c.kind || got.Value != c.want {
			t.Errorf("%q read as %+v (ok=%v), wanted %s %q", c.raw, got, ok, c.kind, c.want)
		}
	}
	for _, bad := range []string{"", "   ", "has a space", strings.Repeat("x", 255)} {
		if _, ok := ClassifyResetIdentifier(bad); ok {
			t.Errorf("%q was read as an identifier", bad)
		}
	}
	// The kind is part of the rate-limit key, so a Student ID that reads
	// like a phone number cannot share a bucket with the number.
	id, _ := ClassifyResetIdentifier("1711000000")
	phone, _ := ClassifyResetIdentifier("01711000000")
	if string(identifierDigest(id)) == string(identifierDigest(phone)) {
		t.Error("a Student ID and a phone number share a rate-limit bucket")
	}
}

// TestPostgresResetUnknownIdentifier: an identifier nobody has answers as a
// hit, sends nothing, and is still counted, so the limit cannot be probed.
func TestPostgresResetUnknownIdentifier(t *testing.T) {
	ctx, db := openResetDB(t)
	f := newRecoveryFixture(t, ctx, db)

	loginID := "1711" + f.suffix()[:6]
	for i := 0; i < ResetMaxPerIdentifier; i++ {
		if err := f.service.RequestPasswordReset(ctx, loginID, f.ip, "en"); err != nil {
			t.Fatalf("attempt %d for a Student ID nobody has: %v", i+1, err)
		}
	}
	f.mail.silent(t)
	if err := f.service.RequestPasswordReset(ctx, loginID, f.ip, "en"); !errors.Is(err, ErrResetRateLimited) {
		t.Fatalf("an identifier with no account was not rate limited: %v", err)
	}
	var logged int64
	db.Model(&ResetRequest{}).
		Where("identifier_sha256 = ?", identifierDigest(ResetIdentifier{Kind: ResetByLoginID, Value: loginID})).
		Count(&logged)
	if logged != int64(ResetMaxPerIdentifier) {
		t.Fatalf("a Student ID nobody has logged %d attempts", logged)
	}
	// Nothing that was never an identifier is counted at all: a stray form
	// submission must not use up a real person's attempts.
	if err := f.service.RequestPasswordReset(ctx, "not an identifier", f.ip, "en"); err != nil {
		t.Fatal(err)
	}
}

// TestPostgresResetByVerifiedRecoveryAddress: the address itself works as the
// identifier, and a confirmed recovery address is preferred over the address
// the account signs in with, because that is the mailbox the person said they
// read.
func TestPostgresResetByVerifiedRecoveryAddress(t *testing.T) {
	ctx, db := openResetDB(t)
	f := newRecoveryFixture(t, ctx, db)

	recovery := "gmail." + f.suffix()[:8] + "@gmail.test"
	token, _ := f.add(t, ctx, recovery, recoveryStartPassword)
	if _, _, err := f.service.VerifyRecoveryEmail(ctx, token); err != nil {
		t.Fatal(err)
	}

	if err := f.service.RequestPasswordReset(ctx, recovery, f.ip, "en"); err != nil {
		t.Fatal(err)
	}
	if to := f.mail.next(t).To; to != recovery {
		t.Fatalf("asked for by the recovery address, the link went to %q", to)
	}
	if err := f.service.RequestPasswordReset(ctx, f.email, f.ip, "en"); err != nil {
		t.Fatal(err)
	}
	if to := f.mail.next(t).To; to != recovery {
		t.Fatalf("asked for by the sign-in address, the link went to %q", to)
	}
	// One account, one link, even though the identifier matched the sign-in
	// address and a recovery address could have matched too.
	var links int64
	db.Model(&ResetRequest{}).Where("user_id = ? AND token_sha256 IS NOT NULL", f.user.ID).Count(&links)
	if links != 2 {
		t.Fatalf("two requests issued %d links", links)
	}
}

// TestPostgresRecoveryEmailCleared: an administrator can take a wrong address
// off an account, which stops it recovering anything and is audited.
func TestPostgresRecoveryEmailCleared(t *testing.T) {
	ctx, db := openResetDB(t)
	f := newRecoveryFixture(t, ctx, db)

	address := "wrong." + f.suffix()[:8] + "@gmail.test"
	token, code := f.add(t, ctx, address, recoveryStartPassword)

	admin := f.user.ID
	if _, cleared, err := f.service.ClearRecoveryEmail(ctx, &admin, f.user.ID); err != nil || cleared != address {
		t.Fatalf("clear the address: %q %v", cleared, err)
	}
	if state := f.state(t, ctx); state.Email != "" || state.Verified || state.PendingExpiresAt != nil {
		t.Fatalf("after clearing, the state is %+v", state)
	}
	// The confirmation that was outstanding dies with it, by link and by code.
	if _, _, err := f.service.VerifyRecoveryEmail(ctx, token); !errors.Is(err, ErrRecoveryVerificationInvalid) {
		t.Fatalf("a cleared address was still confirmable by link: %v", err)
	}
	if _, _, err := f.service.VerifyRecoveryEmailByCode(ctx, f.user.ID, code); !errors.Is(err, ErrRecoveryVerificationInvalid) {
		t.Fatalf("a cleared address was still confirmable by code: %v", err)
	}
	var events int64
	db.Table("audit_events").Where("target_id = ? AND action = ?", f.user.ID, "user.recovery_email_cleared").Count(&events)
	if events != 1 {
		t.Fatalf("clearing an address recorded %d audit events", events)
	}
	// Clearing an account that has no address is not an error and records
	// nothing: an administrator should not have to check first.
	if _, cleared, err := f.service.ClearRecoveryEmail(ctx, &admin, f.user.ID); err != nil || cleared != "" {
		t.Fatalf("clearing nothing answered %q %v", cleared, err)
	}
	db.Table("audit_events").Where("target_id = ? AND action = ?", f.user.ID, "user.recovery_email_cleared").Count(&events)
	if events != 1 {
		t.Fatalf("clearing nothing recorded an audit event (%d in all)", events)
	}
}

// TestPostgresResetRevokesSessionsAndNotifies: after a reset through a link
// every session is gone and the mailbox is told, which is the only warning
// the owner of a hijacked account gets.
func TestPostgresResetRevokesSessionsAndNotifies(t *testing.T) {
	ctx, db := openResetDB(t)
	f := newRecoveryFixture(t, ctx, db)

	recovery := "sessions." + f.suffix()[:8] + "@gmail.test"
	token, _ := f.add(t, ctx, recovery, recoveryStartPassword)
	if _, _, err := f.service.VerifyRecoveryEmail(ctx, token); err != nil {
		t.Fatal(err)
	}

	// Three devices signed in.
	for i := 0; i < 3; i++ {
		if _, err := f.service.Login(ctx, f.email, recoveryStartPassword); err != nil {
			t.Fatalf("sign in %d: %v", i+1, err)
		}
	}
	var live int64
	db.Model(&Session{}).Where("user_id = ? AND revoked_at IS NULL", f.user.ID).Count(&live)
	if live != 3 {
		t.Fatalf("%d sessions were live before the reset", live)
	}

	if err := f.service.RequestPasswordReset(ctx, recovery, f.ip, "en"); err != nil {
		t.Fatal(err)
	}
	reset := linkToken(t, f.mail.next(t))
	_, revoked, err := f.service.CompletePasswordReset(ctx, reset, "AfterTheReset!2026", "bn")
	if err != nil {
		t.Fatal(err)
	}
	if revoked != 3 {
		t.Fatalf("the reset reported %d sessions signed out, not 3", revoked)
	}
	db.Model(&Session{}).Where("user_id = ? AND revoked_at IS NULL", f.user.ID).Count(&live)
	if live != 0 {
		t.Fatalf("%d sessions survived the reset", live)
	}
	notice := f.mail.next(t)
	if notice.To != recovery {
		t.Fatalf("the password-change notice went to %q", notice.To)
	}
	if !strings.Contains(notice.Subject, "পাসওয়ার্ড") {
		t.Fatalf("asked for in Bangla, the notice subject reads %q", notice.Subject)
	}
	// Asked for in Bangla, so the notice leads in Bangla and still carries
	// English underneath: a family may read either.
	bangla := strings.Index(notice.Text, "রিসেট লিংক দিয়ে")
	english := strings.Index(notice.Text, "has just been set using a reset link")
	if bangla < 0 || english < 0 || bangla > english {
		t.Fatalf("the notice is not bilingual with Bangla first: %q", notice.Text)
	}
	// The old password is gone and the new one works.
	if _, err := f.service.Login(ctx, f.email, recoveryStartPassword); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("the old password still signed in: %v", err)
	}
	if _, err := f.service.Login(ctx, f.email, "AfterTheReset!2026"); err != nil {
		t.Fatalf("the new password did not sign in: %v", err)
	}
}

// TestRecoveryEmailWithoutRelay: with no mail relay the feature is off and
// says so, instead of storing an address that could never be confirmed.
func TestRecoveryEmailWithoutRelay(t *testing.T) {
	const id = "27c3ae08-b2ae-4941-bb12-3569e264383f"
	hash, err := HashPassword(recoveryStartPassword)
	if err != nil {
		t.Fatal(err)
	}
	repo := &memoryRepository{
		user:     User{ID: id, Email: "teacher@example.test", PasswordHash: hash, Role: "teacher", IsActive: true},
		sessions: make(map[string]Session),
	}
	service, err := NewService(repo, []byte(strings.Repeat("k", 32)))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	state, err := service.RecoveryEmailState(ctx, id)
	if err != nil || state.Available || state.Verified || state.Email != "" {
		t.Fatalf("with no relay the state is %+v (%v)", state, err)
	}
	if _, err := service.SetRecoveryEmail(ctx, id, "a@b.test", recoveryStartPassword, "", "en"); !errors.Is(err, ErrRecoveryEmailUnavailable) {
		t.Fatalf("with no relay adding an address answered %v", err)
	}
	if _, _, err := service.VerifyRecoveryEmail(ctx, "token"); !errors.Is(err, ErrRecoveryEmailUnavailable) {
		t.Fatalf("with no relay confirming answered %v", err)
	}
	if _, _, err := service.VerifyRecoveryEmailByCode(ctx, id, "123456"); !errors.Is(err, ErrRecoveryEmailUnavailable) {
		t.Fatalf("with no relay confirming by code answered %v", err)
	}
	if _, _, err := service.ClearRecoveryEmail(ctx, nil, id); !errors.Is(err, ErrRecoveryEmailUnavailable) {
		t.Fatalf("with no relay clearing answered %v", err)
	}
}

// TestRecoveryAddress is the rule about where a link may go, in one place: a
// confirmed address first, the sign-in address second, and nothing for a
// student login that has neither.
func TestRecoveryAddress(t *testing.T) {
	gmail := "family@gmail.test"
	verified := time.Now().UTC()
	for name, c := range map[string]struct {
		user User
		want string
	}{
		"confirmed recovery address wins": {
			User{Email: "teacher@school.test", RecoveryEmail: &gmail, RecoveryEmailVerifiedAt: &verified}, gmail,
		},
		"an unconfirmed one is ignored": {
			User{Email: "teacher@school.test", RecoveryEmail: &gmail}, "teacher@school.test",
		},
		"the sign-in address is used when there is no recovery address": {
			User{Email: "teacher@school.test"}, "teacher@school.test",
		},
		"a student login with a placeholder address has nowhere to send": {
			User{Email: "student-00112233@" + PlaceholderDomain}, "",
		},
		"a student login's unconfirmed address is still nowhere": {
			User{Email: "student-00112233@" + PlaceholderDomain, RecoveryEmail: &gmail}, "",
		},
		"a student login's confirmed address is where": {
			User{Email: "student-00112233@" + PlaceholderDomain, RecoveryEmail: &gmail, RecoveryEmailVerifiedAt: &verified}, gmail,
		},
	} {
		if got := c.user.RecoveryAddress(); got != c.want {
			t.Errorf("%s: got %q, wanted %q", name, got, c.want)
		}
	}
}

// TestNormalizeRecoveryCode covers what people actually type.
func TestNormalizeRecoveryCode(t *testing.T) {
	for raw, want := range map[string]string{
		"123456":   "123456",
		" 123456 ": "123456",
		"123 456":  "123456",
		"123-456":  "123456",
		"১২৩৪৫৬":   "123456",
	} {
		got, ok := NormalizeRecoveryCode(raw)
		if !ok || got != want {
			t.Errorf("%q read as %q (ok=%v), wanted %q", raw, got, ok, want)
		}
	}
	for _, bad := range []string{"", "12345", "1234567", "12a456", "abcdef"} {
		if got, ok := NormalizeRecoveryCode(bad); ok {
			t.Errorf("%q was read as the code %q", bad, got)
		}
	}
}

// TestMaskEmail: enough to recognise, not enough to copy.
func TestMaskEmail(t *testing.T) {
	for raw, want := range map[string]string{
		"rayhan@gmail.com": "ra•••••@gmail.com",
		"abc@gmail.com":    "a•••••@gmail.com",
		"a@b.test":         "a•••••@b.test",
		"not-an-address":   "not-an-address",
	} {
		if got := MaskEmail(raw); got != want {
			t.Errorf("MaskEmail(%q) = %q, wanted %q", raw, got, want)
		}
	}
}
