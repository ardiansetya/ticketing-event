CREATE TABLE notifications (
    id         uuid PRIMARY KEY,
    order_id   uuid NOT NULL UNIQUE, -- one e-ticket per order; attempts counts tries
    channel    text NOT NULL,
    status     text NOT NULL CHECK (status IN ('SENT', 'FAILED')),
    attempts   int NOT NULL DEFAULT 0,
    last_error text,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE processed_events (
    event_id     uuid NOT NULL,
    consumer     text NOT NULL,
    processed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (event_id, consumer)
);
