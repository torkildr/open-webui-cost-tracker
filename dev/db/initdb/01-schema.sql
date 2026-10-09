-- Minimal Open WebUI schema for local development.
--
-- Mirrors only the tables and columns the tracker reads (see
-- spec/data-model.md). Column names, types and indexes follow Open WebUI's
-- chat_message migration (8452d01d26d7); unrelated columns are omitted.
-- Idempotent, so `make mock-sql` can add tables to an existing dev database.

CREATE TABLE IF NOT EXISTS "user" (
	id         text PRIMARY KEY,
	name       text NOT NULL,
	email      text NOT NULL,
	role       text NOT NULL DEFAULT 'user',
	created_at bigint NOT NULL,
	updated_at bigint NOT NULL
);

-- Workspace/admin model entries; deleted models leave chat_message.model_id
-- dangling. meta is JSON stored as text (Open WebUI's JSONField); params is
-- omitted.
CREATE TABLE IF NOT EXISTS model (
	id            text PRIMARY KEY,
	user_id       text,
	base_model_id text,
	name          text,
	meta          text,
	is_active     boolean DEFAULT true,
	created_at    bigint,
	updated_at    bigint
);
ALTER TABLE model ADD COLUMN IF NOT EXISTS meta text;

CREATE TABLE IF NOT EXISTS chat (
	id         text PRIMARY KEY,
	user_id    text NOT NULL,
	title      text NOT NULL,
	chat       json,
	created_at bigint NOT NULL,
	updated_at bigint NOT NULL
);

CREATE TABLE IF NOT EXISTS chat_message (
	id         text PRIMARY KEY,
	chat_id    text NOT NULL REFERENCES chat(id) ON DELETE CASCADE,
	user_id    text,
	role       text NOT NULL,
	parent_id  text,
	content    text,
	model_id   text,
	usage      json,
	done       boolean NOT NULL DEFAULT true,
	error      json,
	created_at bigint NOT NULL,
	updated_at bigint NOT NULL
);

CREATE INDEX IF NOT EXISTS chat_message_chat_id_idx        ON chat_message (chat_id);
CREATE INDEX IF NOT EXISTS chat_message_created_at_idx     ON chat_message (created_at);
CREATE INDEX IF NOT EXISTS chat_message_model_created_idx  ON chat_message (model_id, created_at);
CREATE INDEX IF NOT EXISTS chat_message_user_created_idx   ON chat_message (user_id, created_at);
