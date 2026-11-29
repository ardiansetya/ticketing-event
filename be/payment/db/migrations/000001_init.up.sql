CREATE TABLE payments (
    id            uuid PRIMARY KEY,
    order_id      uuid NOT NULL UNIQUE, -- one payment per order (FR-PY-3)
    amount        bigint NOT NULL CHECK (amount >= 0),
    status        text NOT NULL CHECK (status IN ('PROCESSING', 'SUCCEEDED', 'FAILED')),
    simulate_fail boolean NOT NULL DEFAULT false, -- mock only: lets a restart finish an in-flight payment the same way
    created_at    timestamptz NOT NULL DEFAULT now()
);
