-- One-time, hashed invitations. Pending users cannot authenticate until redeemed.
CREATE TABLE account_invitations (
    user_id uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    token_hash bytea NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    expires_at timestamptz NOT NULL DEFAULT (now() + interval '48 hours')
);
