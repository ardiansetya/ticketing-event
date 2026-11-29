CREATE TABLE users (
    id            uuid PRIMARY KEY,
    email         text NOT NULL UNIQUE,
    password_hash text NOT NULL,
    role          text NOT NULL CHECK (role IN ('buyer', 'organizer')),
    created_at    timestamptz NOT NULL DEFAULT now()
);
