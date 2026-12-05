package httpapi

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/auth"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/database"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/mailer"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/users"
)

// What the recovery-email endpoints look like from outside: who may call
// them, what the public confirmation routes answer, and that "forgot
// password" by a Student ID gives away nothing about which accounts exist.
//
// TestPostgresForgotPasswordEndpoints next door covers the same for the
// address-only path this extends.
func TestPostgresRecoveryEmailEndpoints(t *testing.T) {
	dsn := os.Getenv("AUTH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("AUTH_TEST_DATABASE_URL is unset")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	db, err := database.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	// Other integration tests can edit the shared role matrix; restore the
	// grants this one depends on.
	if err := db.Exec("INSERT INTO role_permissions (role_id,permission_id) VALUES ('teacher','auth:read_self'),('teacher','auth:password_change_self'),('student','auth:read_self'),('student','auth:password_change_self'),('admin','users:read'),('admin','users:update') ON CONFLICT DO NOTHING").Error; err != nil {
		t.Fatal(err)
	}
	var random [6]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	suffix := hex.EncodeToString(random[:])
	clientIP := "2001:db8:re:" + suffix + "::1"
	const startPassword = "Old-account-password-2026!"

	service, err := auth.NewService(auth.NewRepository(db), bytes.Repeat([]byte{0x52}, 32))
	if err != nil {
		t.Fatal(err)
	}
	makeUser := func(label, role string) auth.User {
		user, err := service.BootstrapUser(ctx, label+"-re-"+suffix+"@example.test", startPassword, role)
		if err != nil {
			t.Fatal(err)
		}
		return user
	}
	teacher := makeUser("teacher", "teacher")
	admin := makeUser("admin", "admin")
	// A student login: a sign-in ID and the placeholder address a login
	// without a mailbox gets. This is the account the feature exists for.
	placeholder, err := auth.PlaceholderEmail()
	if err != nil {
		t.Fatal(err)
	}
	student, err := service.BootstrapUser(ctx, placeholder, startPassword, "student")
	if err != nil {
		t.Fatal(err)
	}
	loginID := "S-" + strings.ToUpper(suffix)
	if err := db.Exec("UPDATE users SET login_id = ?, display_name = ? WHERE id = ?", loginID, "Rumi Akter", student.ID).Error; err != nil {
		t.Fatal(err)
	}
	ids := []string{teacher.ID, admin.ID, student.ID}
	t.Cleanup(func() {
		_ = db.Exec("DELETE FROM recovery_email_verifications WHERE user_id IN ?", ids).Error
		_ = db.Exec("DELETE FROM password_reset_requests WHERE user_id IN ? OR requester_ip = ?", ids, clientIP).Error
		_ = db.Exec("DELETE FROM audit_events WHERE target_id IN ?", ids).Error
		_ = db.Exec("DELETE FROM users WHERE id IN ?", ids).Error
	})

	userService := users.NewService(users.NewRepository(db))
	call := func(router http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
		if headers == nil {
			headers = map[string]string{}
		}
		// What nginx forwards: one address, the client's own.
		headers["X-Forwarded-For"] = clientIP
		return perform(router, method, path, body, nil, headers)
	}

	// 1. With no relay the page is told the feature is off and given a
	//    reason, rather than a field that could never work.
	off := NewRouterWithAll(service, true, nil, nil, userService, nil, nil)
	offSession := signInFor(t, off, teacher.Email, startPassword)
	state := call(off, http.MethodGet, "/auth/recovery-email", "", bearer(offSession))
	if state.Code != http.StatusOK || !strings.Contains(state.Body.String(), `"available":false`) {
		t.Fatalf("the state with no relay: %d %s", state.Code, state.Body.String())
	}
	refused := call(off, http.MethodPost, "/auth/recovery-email", `{"email":"a@b.test","current_password":"`+startPassword+`"}`, bearer(offSession))
	if refused.Code != http.StatusServiceUnavailable || !strings.Contains(refused.Body.String(), "recovery_email_unavailable") {
		t.Fatalf("adding an address with no relay: %d %s", refused.Code, refused.Body.String())
	}

	// 2. Switch a relay on.
	sink := sinkMailer{sent: make(chan mailer.Message, 16)}
	if err := service.EnablePasswordResetEmail(auth.NewRepository(db), sink, "https://school.example.test", nil, nil); err != nil {
		t.Fatal(err)
	}
	router := NewRouterWithAll(service, true, nil, nil, userService, nil, nil)
	next := func() mailer.Message {
		t.Helper()
		select {
		case message := <-sink.sent:
			return message
		case <-time.After(10 * time.Second):
			t.Fatal("no message was sent")
			return mailer.Message{}
		}
	}
	silent := func(what string) {
		t.Helper()
		select {
		case message := <-sink.sent:
			t.Fatalf("%s sent mail to %q (%q)", what, message.To, message.Subject)
		case <-time.After(400 * time.Millisecond):
		}
	}

	// 3. Signing in is not enough to add an address: a borrowed browser must
	//    not be able to point the account's recovery at a stranger's mailbox.
	session := signInFor(t, router, loginID, startPassword)
	address := "family." + suffix + "@gmail.test"
	wrong := call(router, http.MethodPost, "/auth/recovery-email", `{"email":"`+address+`","current_password":"not-the-password"}`, bearer(session))
	if wrong.Code != http.StatusBadRequest || !strings.Contains(wrong.Body.String(), "invalid_current_password") {
		t.Fatalf("a wrong password: %d %s", wrong.Code, wrong.Body.String())
	}
	silent("a refused attempt")
	// Never 401 here, because the client reads 401 as an expired session and
	// signs the person out mid-form.
	if wrong.Code == http.StatusUnauthorized {
		t.Fatal("a wrong current password answered 401, which signs the client out")
	}
	// Not an address at all.
	bad := call(router, http.MethodPost, "/auth/recovery-email", `{"email":"not-an-address","current_password":"`+startPassword+`"}`, bearer(session))
	if bad.Code != http.StatusBadRequest || !strings.Contains(bad.Body.String(), "invalid_recovery_email") {
		t.Fatalf("a malformed address: %d %s", bad.Code, bad.Body.String())
	}
	// And signing in at all is required.
	anonymous := call(router, http.MethodGet, "/auth/recovery-email", "", nil)
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("an anonymous read of the state: %d", anonymous.Code)
	}

	// 4. Adding the address: stored unconfirmed, a message with a link and a
	//    code, and nothing it can do until one comes back.
	added := call(router, http.MethodPost, "/auth/recovery-email", `{"email":"`+address+`","current_password":"`+startPassword+`","language":"bn"}`, bearer(session))
	if added.Code != http.StatusAccepted {
		t.Fatalf("add an address: %d %s", added.Code, added.Body.String())
	}
	var addedBody struct {
		Data struct {
			Email            string `json:"email"`
			Verified         bool   `json:"verified"`
			PendingExpiresAt string `json:"pending_expires_at"`
			Available        bool   `json:"available"`
		} `json:"data"`
	}
	if err := json.Unmarshal(added.Body.Bytes(), &addedBody); err != nil {
		t.Fatal(err)
	}
	if addedBody.Data.Email != address || addedBody.Data.Verified || addedBody.Data.PendingExpiresAt == "" || !addedBody.Data.Available {
		t.Fatalf("after adding, the state is %+v", addedBody.Data)
	}
	message := next()
	if message.To != address {
		t.Fatalf("the confirmation went to %q", message.To)
	}
	token := tokenFromLink(t, message.Text, "/verify-email?token=")

	// An unconfirmed address recovers nothing, by the address or by the
	// Student ID, and both answer exactly as a hit would.
	byAddress := call(router, http.MethodPost, "/auth/password/forgot", `{"identifier":"`+address+`"}`, nil)
	byID := call(router, http.MethodPost, "/auth/password/forgot", `{"identifier":"`+loginID+`"}`, nil)
	for name, answer := range map[string]*httptest.ResponseRecorder{"by the address": byAddress, "by the Student ID": byID} {
		if answer.Code != http.StatusAccepted || !strings.Contains(answer.Body.String(), `"sent":true`) {
			t.Fatalf("forgot password %s while unconfirmed: %d %s", name, answer.Code, answer.Body.String())
		}
	}
	silent("an unconfirmed address")

	// 5. The public confirmation routes. The link is opened wherever the
	//    mailbox is read, so they take no session at all.
	target := call(router, http.MethodGet, "/auth/recovery-email/verify?token="+token, "", nil)
	if target.Code != http.StatusOK || !strings.Contains(target.Body.String(), "Rumi Akter") {
		t.Fatalf("check the confirmation link: %d %s", target.Code, target.Body.String())
	}
	// The page is reached by anyone holding the link, so it shows the
	// address with most of the mailbox name hidden.
	if strings.Contains(target.Body.String(), address) {
		t.Fatalf("the confirmation page gave away the whole address: %s", target.Body.String())
	}
	if !strings.Contains(target.Body.String(), auth.MaskEmail(address)) {
		t.Fatalf("the confirmation page does not show the masked address: %s", target.Body.String())
	}
	confirmed := call(router, http.MethodPost, "/auth/recovery-email/verify", `{"token":"`+token+`"}`, nil)
	if confirmed.Code != http.StatusOK || !strings.Contains(confirmed.Body.String(), `"verified":true`) {
		t.Fatalf("confirm by link: %d %s", confirmed.Code, confirmed.Body.String())
	}
	// Single use, and an unknown token answers the same way, so a guess
	// learns nothing.
	again := call(router, http.MethodPost, "/auth/recovery-email/verify", `{"token":"`+token+`"}`, nil)
	unknown := call(router, http.MethodPost, "/auth/recovery-email/verify", `{"token":"never-issued"}`, nil)
	for name, answer := range map[string]*httptest.ResponseRecorder{"a used link": again, "an unknown link": unknown} {
		if answer.Code != http.StatusBadRequest || !strings.Contains(answer.Body.String(), "invalid_recovery_verification") {
			t.Fatalf("%s: %d %s", name, answer.Code, answer.Body.String())
		}
	}
	if again.Body.String() != unknown.Body.String() {
		t.Fatalf("a used link and an unknown one answer differently:\n%s\n%s", again.Body.String(), unknown.Body.String())
	}

	// 6. Now the Student ID recovers the account, and the link goes to the
	//    confirmed address.
	if answer := call(router, http.MethodPost, "/auth/password/forgot", `{"identifier":"`+loginID+`"}`, nil); answer.Code != http.StatusAccepted {
		t.Fatalf("forgot password by Student ID: %d %s", answer.Code, answer.Body.String())
	}
	reset := next()
	if reset.To != address {
		t.Fatalf("the reset link went to %q", reset.To)
	}
	resetToken := tokenFromLink(t, reset.Text, "/reset-password?token=")
	done := call(router, http.MethodPost, "/auth/password/reset", `{"token":"`+resetToken+`","new_password":"Student-chosen-password-26!","language":"bn"}`, nil)
	if done.Code != http.StatusOK {
		t.Fatalf("set the password through the link: %d %s", done.Code, done.Body.String())
	}
	// The account is told its password changed, at the address that
	// recovered it.
	notice := next()
	if notice.To != address || !strings.Contains(notice.Subject, "পাসওয়ার্ড") {
		t.Fatalf("the password-change notice was %q to %q", notice.Subject, notice.To)
	}
	// The old password is gone; the chosen one signs in with the Student ID.
	if answer := call(router, http.MethodPost, "/auth/login", `{"identifier":"`+loginID+`","password":"`+startPassword+`"}`, nil); answer.Code == http.StatusOK {
		t.Fatal("the old password still signs in")
	}
	if answer := call(router, http.MethodPost, "/auth/login", `{"identifier":"`+loginID+`","password":"Student-chosen-password-26!"}`, nil); answer.Code != http.StatusOK {
		t.Fatalf("the chosen password does not sign in: %d %s", answer.Code, answer.Body.String())
	}

	// 7. The code fallback, for a reader whose mail client swallowed the
	//    link. The reset signed every session out, so sign in again first.
	session = signInFor(t, router, loginID, "Student-chosen-password-26!")
	second := "second." + suffix + "@gmail.test"
	if answer := call(router, http.MethodPost, "/auth/recovery-email", `{"email":"`+second+`","current_password":"Student-chosen-password-26!"}`, bearer(session)); answer.Code != http.StatusAccepted {
		t.Fatalf("change the address: %d %s", answer.Code, answer.Body.String())
	}
	// Two messages, in no fixed order: the confirmation to the new address
	// and the notice to the one it replaced.
	var code string
	for i := 0; i < 2; i++ {
		switch message := next(); message.To {
		case second:
			code = sixDigits(t, message.Text)
		case address:
			if !strings.Contains(message.Subject, "recovery email") {
				t.Errorf("the notice to the replaced address reads %q", message.Subject)
			}
		default:
			t.Fatalf("an unexpected message to %q", message.To)
		}
	}
	if code == "" {
		t.Fatal("the new address was not sent a confirmation")
	}
	if answer := call(router, http.MethodPost, "/auth/recovery-email/code", `{"code":"000000x"}`, bearer(session)); answer.Code != http.StatusBadRequest {
		t.Fatalf("a malformed code: %d %s", answer.Code, answer.Body.String())
	}
	if answer := call(router, http.MethodPost, "/auth/recovery-email/code", `{"code":"`+code+`"}`, bearer(session)); answer.Code != http.StatusOK {
		t.Fatalf("confirm by code: %d %s", answer.Code, answer.Body.String())
	}

	// 8. What an administrator sees on the user record, and the clear.
	adminSession := signInFor(t, router, admin.Email, startPassword)
	record := call(router, http.MethodGet, "/users/"+student.ID, "", bearer(adminSession))
	if record.Code != http.StatusOK {
		t.Fatalf("read the user record: %d %s", record.Code, record.Body.String())
	}
	if !strings.Contains(record.Body.String(), `"recovery_email":"`+second+`"`) ||
		!strings.Contains(record.Body.String(), `"recovery_email_verified":true`) {
		t.Fatalf("the user record does not show the confirmed address: %s", record.Body.String())
	}
	// A teacher may not clear somebody else's.
	if answer := call(router, http.MethodDelete, "/users/"+student.ID+"/recovery-email", "", bearer(signInFor(t, router, teacher.Email, startPassword))); answer.Code != http.StatusForbidden {
		t.Fatalf("a teacher clearing another account's address: %d %s", answer.Code, answer.Body.String())
	}
	cleared := call(router, http.MethodDelete, "/users/"+student.ID+"/recovery-email", "", bearer(adminSession))
	if cleared.Code != http.StatusOK || !strings.Contains(cleared.Body.String(), `"cleared":true`) {
		t.Fatalf("clear the address: %d %s", cleared.Code, cleared.Body.String())
	}
	record = call(router, http.MethodGet, "/users/"+student.ID, "", bearer(adminSession))
	if strings.Contains(record.Body.String(), second) || !strings.Contains(record.Body.String(), `"recovery_email_verified":false`) {
		t.Fatalf("after clearing, the record reads %s", record.Body.String())
	}
	var audited int64
	db.Table("audit_events").Where("target_id = ? AND action = ?", student.ID, "user.recovery_email_cleared").Count(&audited)
	if audited != 1 {
		t.Fatalf("clearing recorded %d audit events", audited)
	}
	// With nothing to recover with, the Student ID sends nothing again — and
	// still answers as a hit.
	if answer := call(router, http.MethodPost, "/auth/password/forgot", `{"identifier":"`+loginID+`"}`, nil); answer.Code != http.StatusAccepted {
		t.Fatalf("forgot password after clearing: %d %s", answer.Code, answer.Body.String())
	}
	silent("a cleared address")
	// A malformed id is a 400, not a database error.
	if answer := call(router, http.MethodDelete, "/users/not-a-uuid/recovery-email", "", bearer(adminSession)); answer.Code != http.StatusBadRequest {
		t.Fatalf("clearing with a malformed id: %d %s", answer.Code, answer.Body.String())
	}
}

// signInFor signs in and returns the access token.
func signInFor(t *testing.T, router http.Handler, identifier, password string) string {
	t.Helper()
	response := perform(router, http.MethodPost, "/auth/login", `{"identifier":"`+identifier+`","password":"`+password+`"}`, nil, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("sign in as %s: %d %s", identifier, response.Code, response.Body.String())
	}
	var body struct {
		Data struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body.Data.AccessToken
}

// bearer is the header an access token travels in.
func bearer(access string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + access}
}

// tokenFromLink pulls a token out of the first link in a message body.
func tokenFromLink(t *testing.T, text, marker string) string {
	t.Helper()
	index := strings.Index(text, marker)
	if index < 0 {
		t.Fatalf("no %q link in the message: %q", marker, text)
	}
	raw := text[index+len(marker):]
	if cut := strings.IndexAny(raw, " \r\n"); cut >= 0 {
		raw = raw[:cut]
	}
	return raw
}

// sixDigits finds the 6-digit fallback code in a message body.
func sixDigits(t *testing.T, text string) string {
	t.Helper()
	for i := 0; i < len(text); i++ {
		if text[i] < '0' || text[i] > '9' {
			continue
		}
		j := i
		for j < len(text) && text[j] >= '0' && text[j] <= '9' {
			j++
		}
		if j-i == 6 {
			return text[i:j]
		}
		i = j
	}
	t.Fatalf("no 6-digit code in the message: %q", text)
	return ""
}
