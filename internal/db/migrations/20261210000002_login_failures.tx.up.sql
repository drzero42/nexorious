-- Failed logins counted per client address and per submitted username, each
-- over a window that starts at the first failure (#1753). The username is
-- stored as its SHA-256, since it is whatever was typed, sometimes a password.
-- Only internal/loginlimit writes it; expired rows are deleted by the
-- expired-session cleanup job.
CREATE TABLE login_failures (
    kind text NOT NULL,
    key text NOT NULL,
    window_start timestamp with time zone NOT NULL,
    failures integer NOT NULL,
    CONSTRAINT login_failures_kind_check CHECK (kind IN ('address', 'username'))
);

ALTER TABLE ONLY login_failures
    ADD CONSTRAINT login_failures_pkey PRIMARY KEY (kind, key);

CREATE INDEX login_failures_window_start_idx ON login_failures (window_start);
