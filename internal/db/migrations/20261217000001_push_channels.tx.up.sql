-- Push channels (#1925): one browser on one device where a user turned on push
-- notifications. The endpoint is unique across the server, so a browser has at
-- most one push channel, owned by the last user who turned push on there.
CREATE TABLE push_channels (
    id text NOT NULL,
    user_id text NOT NULL,
    name text NOT NULL,
    endpoint text NOT NULL,
    p256dh text NOT NULL,
    auth text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE ONLY push_channels
    ADD CONSTRAINT push_channels_pkey PRIMARY KEY (id);
ALTER TABLE ONLY push_channels
    ADD CONSTRAINT push_channels_endpoint_key UNIQUE (endpoint);
ALTER TABLE ONLY push_channels
    ADD CONSTRAINT push_channels_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;

CREATE INDEX push_channels_user_id_idx ON push_channels (user_id);

-- The server's VAPID key pair, generated on first need and shared by every
-- instance. The single row is keyed by a constant, so two instances racing to
-- create it end up with one. The private key is encrypted at rest.
CREATE TABLE vapid_keys (
    id boolean DEFAULT true NOT NULL,
    public_key text NOT NULL,
    encrypted_private_key text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT vapid_keys_pkey PRIMARY KEY (id),
    CONSTRAINT vapid_keys_single_row CHECK (id)
);
