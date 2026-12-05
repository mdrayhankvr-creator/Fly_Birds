-- A recovery email on the account, and "forgot password" by any identifier.
--
-- Why a second address at all: most students sign in with a Student ID or a
-- phone number and have the placeholder address a student login gets
-- (auth.PlaceholderDomain), so there is nowhere to send a reset link. The
-- school cannot give every child a mailbox, but most families already have
-- one Gmail address. This lets the account carry that address itself.
--
-- The address is only worth anything once the person has proved they read
-- that mailbox, so it is useless until verified: recovery_email holds what
-- was typed, recovery_email_verified_at is set only after a link (or the
-- 6-digit code) from that mailbox came back. An unverified address can never
-- receive a reset link; that is the whole point of the flag, because
-- otherwise a mistyped address hands the account to a stranger.
--
-- The address is kept in the clear, like users.email: the system has to send
-- to it, and the person has to see which address they gave. It is never put
-- on a public page.

ALTER TABLE users
    ADD COLUMN recovery_email text,
    ADD COLUMN recovery_email_verified_at timestamptz,
    -- The flag cannot outlive the address: clearing the address clears it.
    ADD CONSTRAINT users_recovery_email_verified_ck
        CHECK (recovery_email_verified_at IS NULL OR recovery_email IS NOT NULL),
    -- An address is either absent or a trimmed, lowercased address. Stored
    -- lowercase so the "forgot password" lookup is a plain equality match.
    ADD CONSTRAINT users_recovery_email_shape_ck
        CHECK (recovery_email IS NULL OR (recovery_email = lower(recovery_email) AND recovery_email <> '' AND length(recovery_email) <= 254 AND position('@' in recovery_email) > 1));

-- "Forgot password" looks an address up here, so it needs an index; only
-- verified rows are ever searched. It is deliberately not unique: a family
-- may put the same Gmail address on each child's account, which is how
-- siblings sharing one mailbox are meant to work.
CREATE INDEX users_recovery_email_idx ON users (recovery_email) WHERE recovery_email_verified_at IS NOT NULL;

-- One pending verification of a recovery address.
--
-- Only the digests are stored, the same way reset links and refresh tokens
-- are: the link in the mailbox and the code in the message are the secrets,
-- and a stolen database must not yield a working one. The address is on the
-- row as well as on users, because the message has to name the address it
-- went to even after the account has moved on to another one.
--
-- code_attempts bounds guessing the 6-digit fallback: a million codes is
-- plenty against a handful of tries, nothing against unlimited ones.
CREATE TABLE recovery_email_verifications (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    email text NOT NULL CHECK (email = lower(email) AND email <> '' AND length(email) <= 254),
    token_sha256 bytea NOT NULL UNIQUE CHECK (octet_length(token_sha256) = 32),
    code_sha256 bytea NOT NULL CHECK (octet_length(code_sha256) = 32),
    code_attempts integer NOT NULL DEFAULT 0 CHECK (code_attempts >= 0),
    requester_ip text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    used_at timestamptz,
    CONSTRAINT recovery_email_verifications_window_ck CHECK (expires_at > created_at)
);

-- The signed-in account's own pending verification, for the code fallback and
-- for the card that shows "waiting for verification".
CREATE INDEX recovery_email_verifications_live_idx ON recovery_email_verifications (user_id, created_at DESC) WHERE used_at IS NULL;
-- How many verification messages one account has asked for lately.
CREATE INDEX recovery_email_verifications_rate_idx ON recovery_email_verifications (user_id, created_at DESC);

-- password_reset_requests.email_sha256 is now the digest of whatever was
-- typed into "forgot password" — an email address, a phone number or a
-- Student ID — because the rate limit has to count attempts for identifiers
-- that have no account too, and those are no longer only addresses.
ALTER TABLE password_reset_requests RENAME COLUMN email_sha256 TO identifier_sha256;
ALTER INDEX password_reset_requests_email_idx RENAME TO password_reset_requests_identifier_idx;

-- One request for a phone number that several siblings share issues one link
-- per child. They must count as a single request against the per-identifier
-- limit, or a family of three would be refused on its first try; so the rows
-- of one request share a group and the limit counts groups, not rows.
ALTER TABLE password_reset_requests ADD COLUMN request_group uuid NOT NULL DEFAULT gen_random_uuid();
