ALTER TABLE cabinet_bots ADD COLUMN notify_new_orders boolean NOT NULL DEFAULT false;
CREATE TABLE cabinet_notification_outbox (
 order_id text PRIMARY KEY REFERENCES cabinet_orders(id) ON DELETE CASCADE,
 messages jsonb NOT NULL,
 next_part integer NOT NULL DEFAULT 0,
 attempts integer NOT NULL DEFAULT 0,
 next_attempt_at timestamptz NOT NULL DEFAULT now(),
 delivered_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX cabinet_notifications_pending ON cabinet_notification_outbox(next_attempt_at) WHERE delivered_at IS NULL;
