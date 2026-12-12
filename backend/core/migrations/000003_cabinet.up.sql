CREATE TABLE cabinet_users (
 id text PRIMARY KEY, email text UNIQUE NOT NULL, name text NOT NULL DEFAULT '',
 telegram_id bigint UNIQUE
);
CREATE TABLE cabinet_challenges (
 id text PRIMARY KEY, email text NOT NULL, digest text NOT NULL, expires_at timestamptz NOT NULL,
 attempts integer NOT NULL DEFAULT 0, created_at timestamptz NOT NULL DEFAULT now(), ip text NOT NULL
);
CREATE INDEX cabinet_challenges_email ON cabinet_challenges(email, created_at);
CREATE INDEX cabinet_challenges_ip ON cabinet_challenges(ip, created_at);
CREATE TABLE cabinet_sessions (
 digest text PRIMARY KEY, user_id text NOT NULL REFERENCES cabinet_users(id) ON DELETE CASCADE,
 expires_at timestamptz NOT NULL
);
CREATE TABLE cabinet_links (
 digest text PRIMARY KEY, user_id text NOT NULL REFERENCES cabinet_users(id) ON DELETE CASCADE,
 expires_at timestamptz NOT NULL
);
CREATE TABLE cabinet_bots (
 id text PRIMARY KEY, owner_id text NOT NULL REFERENCES cabinet_users(id),
 name text NOT NULL, status text NOT NULL DEFAULT 'draft' CHECK(status IN ('draft','connected','active','paused')),
 survey jsonb NOT NULL, revision bigint NOT NULL DEFAULT 1,
 telegram_id bigint UNIQUE, username text NOT NULL DEFAULT '', token bytea,
 webhook_secret text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX cabinet_bots_owner ON cabinet_bots(owner_id);
CREATE TABLE cabinet_connections (
 bot_id text PRIMARY KEY REFERENCES cabinet_bots(id) ON DELETE CASCADE,
 telegram_owner bigint NOT NULL, username text NOT NULL, expires_at timestamptz NOT NULL,
 status text NOT NULL DEFAULT 'pending', url text NOT NULL
);
CREATE UNIQUE INDEX cabinet_pending_owner ON cabinet_connections(telegram_owner) WHERE status = 'pending';
CREATE TABLE cabinet_orders (
 id text PRIMARY KEY, bot_id text NOT NULL REFERENCES cabinet_bots(id) ON DELETE CASCADE,
 received_at timestamptz NOT NULL DEFAULT now(), tg_user_id bigint NOT NULL,
 username text NOT NULL, answers jsonb NOT NULL, status text NOT NULL DEFAULT 'new'
 CHECK(status IN ('new','in_progress','done'))
);
CREATE INDEX cabinet_orders_page ON cabinet_orders(bot_id,id);
CREATE TABLE cabinet_dialogs (
 bot_id text NOT NULL REFERENCES cabinet_bots(id) ON DELETE CASCADE, chat_id bigint NOT NULL,
 survey jsonb NOT NULL, answers jsonb NOT NULL DEFAULT '[]', PRIMARY KEY(bot_id,chat_id)
);
CREATE TABLE cabinet_events (
 bot_id text NOT NULL REFERENCES cabinet_bots(id) ON DELETE CASCADE, user_id bigint NOT NULL,
 kind text NOT NULL CHECK(kind IN ('started','answered','submitted')), day date NOT NULL DEFAULT (now() AT TIME ZONE 'UTC')::date,
 PRIMARY KEY(bot_id,user_id,kind,day)
);
CREATE TABLE cabinet_updates (
 source text NOT NULL, update_id bigint NOT NULL, PRIMARY KEY(source,update_id)
);
