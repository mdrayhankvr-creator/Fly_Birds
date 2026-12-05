-- A refresh token the session has already rotated away from is normally a
-- copied token, and presenting it revokes the session. One case is innocent:
-- the browser cancelled the answer that carried the replacement pair, usually
-- because the person navigated while the app was refreshing, so the only pair
-- they still hold is the superseded one. Remembering the CSRF token that went
-- with each rotated refresh token lets that second presentation prove it is
-- the same pair and not a bare stolen cookie, and used_at lets it be honoured
-- exactly once: a third presentation is a replay again.
ALTER TABLE auth_refresh_history
    ADD COLUMN csrf_hash bytea,
    ADD COLUMN used_at timestamptz,
    ADD CONSTRAINT auth_refresh_history_csrf_ck
        CHECK (csrf_hash IS NULL OR octet_length(csrf_hash) = 32),
    ADD CONSTRAINT auth_refresh_history_used_ck
        CHECK (used_at IS NULL OR used_at >= rotated_at);
