CREATE TABLE events (
    id           uuid PRIMARY KEY,
    organizer_id uuid NOT NULL,
    name         text NOT NULL,
    venue        text NOT NULL,
    starts_at    timestamptz NOT NULL,
    price        bigint NOT NULL CHECK (price >= 0),
    quota        int NOT NULL CHECK (quota > 0),
    remaining    int NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT remaining_in_range CHECK (remaining BETWEEN 0 AND quota)
);
CREATE INDEX events_starts_at_idx ON events (starts_at);

CREATE TABLE processed_events (
    event_id     uuid NOT NULL,
    consumer     text NOT NULL,
    processed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (event_id, consumer)
);
