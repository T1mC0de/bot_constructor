CREATE TABLE spike_orders (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    received_at timestamptz NOT NULL DEFAULT now(),
    answer text NOT NULL CHECK (length(answer) > 0)
);

CREATE INDEX spike_orders_received_at_id_idx ON spike_orders (received_at, id);
