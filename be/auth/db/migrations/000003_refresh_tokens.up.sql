-- One row per issued refresh token (id = JWT jti). Rotation revokes the old row (rotated_at set);
-- logout revokes it without rotated_at. Presenting a revoked token is treated as theft and revokes
-- every session of that user, except a token rotated moments ago (two tabs refreshing at once).
CREATE TABLE refresh_tokens (
    id         uuid PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz NULL,
    rotated_at timestamptz NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX refresh_tokens_user_idx ON refresh_tokens (user_id) WHERE revoked_at IS NULL;
