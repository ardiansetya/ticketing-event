-- Read model: the latest known status of every order. Aggregates per event are a GROUP BY over it,
-- which stays correct when events arrive out of order (a retry can deliver order.created after order.paid).
CREATE TABLE order_facts (
    order_id   uuid PRIMARY KEY,
    event_id   uuid NOT NULL,
    qty        int NOT NULL,
    amount     bigint NOT NULL,
    status     text NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX order_facts_event_idx ON order_facts (event_id, status);

CREATE TABLE email_facts (
    order_id uuid PRIMARY KEY,
    event_id uuid NOT NULL,
    sent_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX email_facts_event_idx ON email_facts (event_id);

CREATE TABLE processed_events (
    event_id     uuid NOT NULL,
    consumer     text NOT NULL,
    processed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (event_id, consumer)
);
