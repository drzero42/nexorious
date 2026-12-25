-- Two-factor sign-in (#2108). Only internal/twofactor writes these tables.

-- A user's Two-factor sign-in: on once confirmed_at is set; before that, a
-- setup waiting for its first code. The secret is encrypted at rest.
-- last_used_step is the 30-second step of the last accepted Authenticator
-- code, so no code is accepted twice. It is a table of its own because the
-- admin user update writes back the whole users row.
CREATE TABLE user_two_factor (
    user_id text NOT NULL,
    encrypted_secret text NOT NULL,
    confirmed_at timestamp with time zone,
    last_used_step bigint DEFAULT 0 NOT NULL,
    wrong_codes integer DEFAULT 0 NOT NULL,
    blocked_until timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE ONLY user_two_factor
    ADD CONSTRAINT user_two_factor_pkey PRIMARY KEY (user_id);
ALTER TABLE ONLY user_two_factor
    ADD CONSTRAINT user_two_factor_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;

-- The unused Recovery codes, as SHA-256; a used one is deleted.
CREATE TABLE recovery_codes (
    user_id text NOT NULL,
    code_hash text NOT NULL
);

ALTER TABLE ONLY recovery_codes
    ADD CONSTRAINT recovery_codes_pkey PRIMARY KEY (user_id, code_hash);
ALTER TABLE ONLY recovery_codes
    ADD CONSTRAINT recovery_codes_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;

-- Sign-ins whose password was right and whose code is still to come. The token
-- is stored as its SHA-256. Expired rows are deleted by the expired-session
-- cleanup job.
CREATE TABLE pending_logins (
    token_hash text NOT NULL,
    user_id text NOT NULL,
    expires_at timestamp with time zone NOT NULL
);

ALTER TABLE ONLY pending_logins
    ADD CONSTRAINT pending_logins_pkey PRIMARY KEY (token_hash);
ALTER TABLE ONLY pending_logins
    ADD CONSTRAINT pending_logins_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;

CREATE INDEX pending_logins_user_id_idx ON pending_logins (user_id);
CREATE INDEX pending_logins_expires_at_idx ON pending_logins (expires_at);
