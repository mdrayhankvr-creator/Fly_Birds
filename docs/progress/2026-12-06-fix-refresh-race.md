# A navigation during a refresh no longer signs people out — 2026-12-06

Branch `fix/refresh-race`, cut from `feature/gmail-recovery` (PR #73), so it
also carries the react-router 7.18.7 security bump. Migration
`1819_refresh_grace.sql`.

## The bug

Found in the full-school test: a person navigating while the app was
refreshing its token was signed out.

The server rotates the refresh cookie and the CSRF token *before* it answers.
When the browser cancels that request — which a navigation does — the answer
carrying the new pair never arrives, so the only pair the person still holds
is the one the server has just superseded. The next refresh presented it, the
server recognised a token it had rotated away from, and treated it as a
replay. Before this branch the grace window (10 s) stopped the *revocation*
but still refused the refresh, so the person was signed out anyway — the
session was simply not revoked while it happened.

## The fix

- **The superseded pair is honoured once.** Inside `RefreshReuseGrace`, now
  **30 s**, the pair a session has just rotated away from is accepted and the
  session continues. `auth_refresh_history` gained `used_at`, so the window is
  spent on first use: a second presentation of the same pair is a replay again
  and revokes the session, as does one that arrives late, one that belongs to
  another session, and one whose CSRF token does not match.
- **The pair must still be a pair.** `auth_refresh_history` also remembers the
  CSRF token that was rotated away with each refresh token, and the grace path
  compares it in constant time. A bare refresh cookie never buys anything.
- **The answer carries a new pair, not the lost one.** Only digests are stored
  — by design — so the superseded pair cannot be re-served. The session rotates
  forward to a pair this second answer can actually deliver, which is what the
  client ends up holding. The pair the cancelled answer carried is recorded as
  superseded like any other, so its late arrival is handled the same way.
- **One refresh at a time on the client, never cancelled.** `refreshSession`
  already shared one in-flight promise; it now also sends `keepalive: true`
  (the browser finishes it even as the page goes away), is never given an
  `AbortSignal`, and retries exactly once when the request fails *without* an
  answer — a cancellation or a dropped connection. A real refusal (an
  `ApiError`) is final, so a genuinely dead session still signs out at once.
- **Every 5xx is logged.** A new `requestLog` middleware gives each request an
  id, returns it as `X-Request-Id`, and writes one line for every answer of
  500 or above: id, method, route *pattern*, status and cause. Handlers reach
  it through `serverError(c, err)`, which replaced 24 places that answered 500
  while discarding the error; panics arrive the same way through the recovery
  middleware. The pattern (`/students/:id`) stands in for the path on purpose,
  and nothing else about the request is written down, so no token, name or
  record id reaches the log. Documented in `docs/OPERATIONS.md` §7.

### A note on what the grace costs

A thief needs both cookies to use the grace window — which is exactly what an
ordinary refresh needs — so it does not widen what a stolen pair can do, and
every use is audited as `auth.refresh_grace_used`. What it buys is that an
honest person who navigates at the wrong moment keeps their session.

## Gates

- `go build`, `go vet` clean. `go test ./... -p 1 -count=1` on a fresh
  disposable database, with the `schoolsetup` and preview fixtures on their own
  purpose-named disposable databases. The two routine fixtures that accept only
  `127.0.0.1:55415` could not run here (another container holds that port) and
  are untouched by this branch.
- New Go coverage: the grace honoured once and the session carried on, the
  recovered pair usable afterwards, a second presentation revoking, a late one
  revoking, a mismatched CSRF token revoking, one device's replay leaving
  another device and another account alone, and the 5xx log line (id, route,
  cause, nothing from the path; a successful answer logs nothing; a
  client-supplied id accepted only when short and plain).
- Three existing tests asserted the old behaviour — that the pair just
  rotated away from is refused at once — and now assert the new one:
  `TestPostgresAuthenticationLifecycle`, `TestPostgresAuthHTTPLifecycle` and
  `TestPostgresPasswordChangeAndRefreshReuse`. Each still requires the second
  presentation to end the session.
- Frontend: `tsc --noEmit`, `npm run build`, `npm run test:unit` 24/24,
  `npm run check:i18n`, `npm audit --omit=dev` 0 vulnerabilities.
- Browser, on m15b1 rebuilt with this branch: new `refresh-race.mjs`
  **12/12** — a refresh caught by a navigation, the superseded pair still
  signing the person in, and the second presentation ending the session —
  plus `suite.mjs` 130/130, `phone-login.mjs` 29/29 and
  `gmail-recovery.mjs` 57/57.
- No real school database, no fbshow and no stored credential was touched.
  Nothing was pushed, merged or deployed.
