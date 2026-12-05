# Recovery email and self-service password recovery — 2026-12-05

Branch `feature/gmail-recovery`, cut from `origin/main` at `0576f371`.
Migration `1818_recovery_email.sql` (band 1801–1849; 1817 was the highest
before this work).

## What the school gets

- **A recovery email on the account.** Under **My account → Security** anyone
  whose role carries `auth:password_change_self` — all six do — adds or
  changes one address. The current password is required to add as well as to
  change it: an address a thief controls *is* the account, so the weaker
  "only changes need the password" would have been a hole.
- **Confirmation before the address counts.** Adding one sends a bilingual
  email with a single-use link and a 6-digit code as a fallback, valid
  **30 minutes**. Only after confirmation is it marked confirmed, and the link
  pair (`GET`/`POST /auth/recovery-email/verify`) is public, because the mail
  is read in whatever browser holds the mailbox. Replacing a confirmed
  address sends the new one a confirmation and tells the old one it was
  replaced, with the new address masked (`ra•••••@gmail.com`).
- **"Forgot password" takes an email, a phone number or a Student ID.** The
  link goes only to an account's **confirmed** address — never to whatever
  was typed, and never to an unconfirmed one. The answer is always the same
  202, so the form cannot be used to find out who has an account, and it is
  rate limited (three links an hour per identifier) and audited.
- **Siblings on one phone number.** Each child's account gets its own link at
  its own confirmed address. The hourly limit counts
  `COUNT(DISTINCT request_group)`, so a family of three is not refused on its
  first attempt, and one child's link never reaches only a sibling's mailbox.
- **After a reset** every other session is signed out and the mailbox is told
  the password changed — for a stolen account that notice is the only warning
  the owner gets.
- **Nothing breaks without SMTP.** The card then explains that the school has
  not set email up yet (`available: false`), and the sign-in page keeps
  naming the school office, exactly as before.
- Admins see confirmed/unconfirmed on the user record and can clear a wrong
  address (`DELETE /users/{id}/recovery-email`, administrator only, audited).
  The address is never rendered on a public page.

## How it is built

- `1818_recovery_email.sql` adds `users.recovery_email` and
  `recovery_email_verified_at` (with shape and consistency checks), the
  `recovery_email_verifications` table, and reshapes the reset log:
  `email_sha256` → `identifier_sha256` plus a `request_group`.
- Only digests are stored — of tokens, of codes, and of the identifier that
  was typed. No secret and no plain identifier is ever written down. Codes
  are compared with `subtle.ConstantTimeCompare` and retire after five
  attempts; rows are claimed inside a transaction, which is what makes a
  link and a code single-use. A verification whose address no longer equals
  `users.recovery_email` is refused, so a stale email cannot confirm a newly
  typed address.
- `auth.User.RecoveryAddress()` is the one rule about where mail may go: a
  confirmed recovery address, else a real sign-in address, else nothing. That
  is what keeps the #59 flow working unchanged for staff who sign in by email
  while students gain the new path.
- Audit events carry the domain only, never the address:
  `user.recovery_email_set`, `…_verified`, `…_cleared`,
  `user.password_reset_requested`, `user.password_reset`.
- No new permission: migration 1301 already grants
  `auth:password_change_self` to every role.
- The school-reset policy was reviewed for 1818 (`internal/admin/reset.go`):
  `recovery_email_verifications` is unseeded and every row belongs to an
  account, so a reset empties it with the accounts.
- Frontend: `RecoveryEmailCard.tsx` in the account page's Security section,
  `VerifyRecoveryEmailPage` at `/verify-email`, a recovery block on the admin
  user record, and `gmailRecoveryTranslations.ts` (EN/BN). The forgot-password
  field is now plain text labelled "Email, phone number or Student ID".
- `docs/HOSTING_FREE.md` §9 is rewritten in both languages: 9.1 Gmail
  (2-Step Verification → App Password → the seven `SMTP_` lines, ~500 messages
  a day free / ~2,000 on Workspace), 9.2 Brevo as the alternative, 9.3 what to
  know before promising it to a school.

## Gates

- `go build ./...`, `go vet ./...`, `gofmt` clean (the repo's working copy is
  CRLF, which `gofmt -l` reports for every file in it).
- `go test ./... -p 1 -count=1` on a fresh disposable database: 31 packages
  passed, 9 have no tests. The four `schoolsetup` and preview fixtures passed
  on their own freshly created, purpose-named disposable databases.
  `TestPostgresClassPlannerPublicationSafety` and
  `TestPostgresCombinedCohortPlanning` did not run: both refuse any DSN but
  `127.0.0.1:55415`, which another stack's container holds on this machine,
  and `m15-testdb` cannot bind it. Neither touches anything this branch
  changes, and CI runs them against its own database.
- New Go coverage: confirmation by link and by code, expiry, single use, a
  wrong code, the current-password requirement, the five-an-hour send limit,
  an unconfirmed address receiving nothing, generic answers for unknown
  identifiers, the shared-phone sibling case, sessions revoked with the
  change notice, clearing, masking, and the no-relay path.
- Frontend: `tsc --noEmit`, `npm run check:i18n` (4408 EN / 4406 BN keys),
  `npm run build`, `npm run test:unit` 24/24.
- Browser, on m15b1 (freshly reseeded demo school) with the fake SMTP relay
  from `e2e/smtp-sink.mjs`: `gmail-recovery.mjs` **57/57**,
  `password-reset.mjs` 30/30, `phone-login.mjs` 29/29, `suite.mjs` 130/130.
- The m15b1 database was dumped before it was reseeded. No real school
  database, no fbshow and no stored credential was touched; no secret is
  recorded in the repo; nothing was pushed, merged or deployed.
