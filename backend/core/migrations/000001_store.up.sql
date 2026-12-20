CREATE TABLE surveys (
    id smallint PRIMARY KEY CHECK (id = 1),
    document json NOT NULL CHECK (json_typeof(document) = 'object')
);

CREATE TABLE orders (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    received_at timestamptz NOT NULL DEFAULT date_trunc('second', statement_timestamp()),
    telegram_user_id bigint NOT NULL,
    username json NOT NULL CHECK (json_typeof(username) = 'string'),
    has_answers boolean NOT NULL
);

CREATE INDEX orders_received_at_id_idx ON orders (received_at, id);

CREATE TABLE order_answers (
    order_id bigint NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    position integer NOT NULL CHECK (position >= 0),
    document json NOT NULL CHECK (json_typeof(document) = 'object'),
    PRIMARY KEY (order_id, position)
);
