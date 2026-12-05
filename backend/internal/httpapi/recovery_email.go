package httpapi

import (
	"errors"
	"net/http"
	"regexp"

	"github.com/gin-gonic/gin"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/auth"
)

// recoveryUUID keeps a malformed path parameter from reaching the database as
// a failed cast rather than a 400.
var recoveryUUID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// The recovery email on an account: the signed-in account adds or changes it,
// the mailbox proves itself through a link or a code, and an administrator
// can clear a wrong one.
//
// The two verification routes are public, because the link is opened wherever
// the mailbox is read — a phone, a shared computer, a browser that was never
// signed in. The token is the only thing that stands for the account there,
// which is why it is single-use and short-lived.

type recoveryEmailRequest struct {
	Email           string `json:"email"`
	CurrentPassword string `json:"current_password"`
	Language        string `json:"language"`
}

type recoveryCodeRequest struct {
	Code string `json:"code"`
}

type recoveryTokenRequest struct {
	Token string `json:"token"`
}

// recoveryEmailError maps the service's errors onto answers that say enough
// to act on and no more.
func recoveryEmailError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, auth.ErrRecoveryEmailInvalid):
		failure(c, http.StatusBadRequest, "invalid_recovery_email", "type a complete email address, such as name@gmail.com")
	case errors.Is(err, auth.ErrRecoveryEmailSame):
		failure(c, http.StatusBadRequest, "recovery_email_unchanged", "that address is already confirmed on this account")
	case errors.Is(err, auth.ErrInvalidCredentials):
		// Never 401: the client reads 401 as an expired session and signs out.
		failure(c, http.StatusBadRequest, "invalid_current_password", "current password is incorrect")
	case errors.Is(err, auth.ErrRecoveryEmailRateLimited):
		failure(c, http.StatusTooManyRequests, "recovery_email_rate_limited", "too many confirmation emails; wait an hour and try again")
	case errors.Is(err, auth.ErrRecoveryVerificationInvalid):
		failure(c, http.StatusBadRequest, "invalid_recovery_verification", "this confirmation link or code is no longer valid; ask for a new one")
	case errors.Is(err, auth.ErrRecoveryEmailUnavailable):
		failure(c, http.StatusServiceUnavailable, "recovery_email_unavailable", "this school does not send email yet; ask the school office")
	case errors.Is(err, auth.ErrInvalidSession):
		failure(c, http.StatusForbidden, "forbidden", "permission denied")
	case errors.Is(err, auth.ErrNotFound):
		failure(c, http.StatusNotFound, "not_found", "user not found")
	default:
		failure(c, http.StatusInternalServerError, "internal_error", "internal server error")
	}
}

// recoveryEmail godoc
// @Summary Report the signed-in account's recovery email and whether it is confirmed
// @Description Also reports whether the school can send email at all, so the page can explain why the field is not offered.
// @Tags authentication
// @Produce json
// @Router /auth/recovery-email [get]
func (h *authHandler) recoveryEmail(c *gin.Context) {
	if !h.available(c) {
		return
	}
	user := c.MustGet("auth_user").(auth.User)
	state, err := h.service.RecoveryEmailState(c.Request.Context(), user.ID)
	if err != nil {
		recoveryEmailError(c, err)
		return
	}
	success(c, http.StatusOK, state)
}

// setRecoveryEmail godoc
// @Summary Add or change the signed-in account's recovery email
// @Description Needs the account's current password. The address is stored unconfirmed and a single-use link, with a 6-digit code as a fallback, is emailed to it; it can receive nothing until one of them comes back. Replacing a confirmed address tells the old one.
// @Tags authentication
// @Accept json
// @Produce json
// @Router /auth/recovery-email [post]
func (h *authHandler) setRecoveryEmail(c *gin.Context) {
	if !h.available(c) {
		return
	}
	var request recoveryEmailRequest
	if !decodeSchoolJSON(c, 4*1024, &request) {
		return
	}
	user := c.MustGet("auth_user").(auth.User)
	state, err := h.service.SetRecoveryEmail(c.Request.Context(), user.ID, request.Email, request.CurrentPassword, resetClientIP(c), resetLanguage(request.Language))
	if err != nil {
		recoveryEmailError(c, err)
		return
	}
	success(c, http.StatusAccepted, state)
}

// confirmRecoveryEmailByCode godoc
// @Summary Confirm the signed-in account's recovery email with the 6-digit code
// @Description The fallback for a reader whose mail client swallowed the link. Guesses are counted; when they run out the confirmation dies and a new message must be asked for.
// @Tags authentication
// @Accept json
// @Produce json
// @Router /auth/recovery-email/code [post]
func (h *authHandler) confirmRecoveryEmailByCode(c *gin.Context) {
	if !h.available(c) {
		return
	}
	var request recoveryCodeRequest
	if !decodeSchoolJSON(c, 1024, &request) {
		return
	}
	user := c.MustGet("auth_user").(auth.User)
	_, email, err := h.service.VerifyRecoveryEmailByCode(c.Request.Context(), user.ID, request.Code)
	if err != nil {
		recoveryEmailError(c, err)
		return
	}
	success(c, http.StatusOK, gin.H{"email": email, "verified": true})
}

// recoveryEmailVerification godoc
// @Summary Check a recovery email confirmation link before using it
// @Description Public: the link is opened wherever the mailbox is read, which is usually not a signed-in browser. The address is returned with its mailbox name hidden.
// @Tags authentication
// @Produce json
// @Router /auth/recovery-email/verify [get]
func (h *authHandler) recoveryEmailVerification(c *gin.Context) {
	if !h.available(c) {
		return
	}
	user, email, err := h.service.RecoveryVerificationTarget(c.Request.Context(), c.Query("token"))
	if err != nil {
		recoveryEmailError(c, err)
		return
	}
	success(c, http.StatusOK, gin.H{"valid": true, "display_name": user.DisplayName, "email": auth.MaskEmail(email)})
}

// confirmRecoveryEmail godoc
// @Summary Confirm a recovery email with the emailed link
// @Description Public and single-use. Afterwards the address can receive password reset links for that account.
// @Tags authentication
// @Accept json
// @Produce json
// @Router /auth/recovery-email/verify [post]
func (h *authHandler) confirmRecoveryEmail(c *gin.Context) {
	if !h.available(c) {
		return
	}
	var request recoveryTokenRequest
	if !decodeSchoolJSON(c, 4*1024, &request) {
		return
	}
	user, email, err := h.service.VerifyRecoveryEmail(c.Request.Context(), request.Token)
	if err != nil {
		recoveryEmailError(c, err)
		return
	}
	success(c, http.StatusOK, gin.H{"verified": true, "display_name": user.DisplayName, "email": auth.MaskEmail(email)})
}

// clearUserRecoveryEmail godoc
// @Summary Clear another account's recovery email
// @Description For a wrong or stale address an administrator is told about. Audited, and it kills any confirmation still outstanding. The account can add a new address itself afterwards.
// @Tags users
// @Produce json
// @Router /users/{id}/recovery-email [delete]
func (h *authHandler) clearUserRecoveryEmail(c *gin.Context) {
	if !h.available(c) {
		return
	}
	actor := c.MustGet("auth_user").(auth.User)
	if !recoveryUUID.MatchString(c.Param("id")) {
		failure(c, http.StatusBadRequest, "invalid_request", "invalid user id")
		return
	}
	actorID := actor.ID
	user, cleared, err := h.service.ClearRecoveryEmail(c.Request.Context(), &actorID, c.Param("id"))
	if err != nil {
		recoveryEmailError(c, err)
		return
	}
	success(c, http.StatusOK, gin.H{"id": user.ID, "cleared": cleared != "", "recovery_email_verified": false})
}
