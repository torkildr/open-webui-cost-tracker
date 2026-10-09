-- Helpers for inserting pretend usage into the mock database.
--
-- Everything lives in the `mock` schema so it never collides with Open WebUI
-- tables. The file is idempotent: `make mock-sql` (and `make reseed`) reapply
-- it to a running database after edits. Examples (psql):
--
--   SELECT mock.add_message('gpt-4o', 'u-01', 1200, 300, 0.0123);
--   SELECT mock.add_message('llama3.1:8b', p_at => now() - interval '2 days');
--   SELECT mock.add_message('gpt-4o', p_usage => '{"prompt_tokens": 10, "completion_tokens": 5}');
--   SELECT mock.add_model('gpt-4o', 'GPT-4o');
--   SELECT mock.seed(p_days => 30, p_per_day => 200);
--   SELECT mock.reset();

CREATE SCHEMA IF NOT EXISTS mock;

-- Model catalog used by mock.seed(). Prices are USD per 1M tokens; NULL means
-- the provider reports no cost (e.g. local Ollama models). `weight` skews how
-- often a model is picked. `name` and `image` (meta.profile_image_url) are
-- what mock.seed() writes to Open WebUI's model table; a NULL name leaves no
-- row (a deleted model), '' an unnamed one. Images include values the tracker
-- must refuse to serve (remote URL, SVG).
CREATE TABLE IF NOT EXISTS mock.model (
	id        text PRIMARY KEY,
	price_in  numeric,
	price_out numeric,
	ollama    boolean NOT NULL DEFAULT false,
	weight    int NOT NULL
);
ALTER TABLE mock.model ADD COLUMN IF NOT EXISTS name text;
ALTER TABLE mock.model ADD COLUMN IF NOT EXISTS image text;

INSERT INTO mock.model (id, name, price_in, price_out, ollama, weight, image) VALUES
	('gpt-4o',             'GPT-4o',          2.50, 10.00, false, 30, 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAACAAAAAgCAYAAABzenr0AAAAbklEQVR42u2XuQ3AMAwDNUI29jAZ1AbcBflsw5KuYMFWd5VA2nEWm0z9ydS9XdBlGS/wsEgE/FMiCv4qEQl/lIiG3yQy4BcJjEBNigQsE94jAQlIACGgT4gQUB9AVDJEKUXUcsQwQUwzxDh1n+cNaG3xPli/CBsAAAAASUVORK5CYII='),
	('gpt-4o-mini',        'GPT-4o mini',     0.15,  0.60, false, 25, 'https://example.test/gpt-4o-mini.png'),
	('claude-sonnet-4',    'Claude Sonnet 4', 3.00, 15.00, false, 20, 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAACAAAAAgCAYAAABzenr0AAAAbklEQVR42u2XuQ3AMAwDtWVG8ayZxgbcBflsw5KuYMFWd5VA2lkOm0z9ydS9XdBlGS/wsEgE/FMiCv4qEQl/lIiG3yQy4BcJjEBNigQsE94jAQlIACGgT4gQUB9AVDJEKUXUcsQwQUwzxDh1n+cNM9rFXOGsx5MAAAAASUVORK5CYII='),
	('claude-haiku-4',     NULL,              0.80,  4.00, false, 10, NULL),
	('gemini-2.5-pro',     'Gemini 2.5 Pro',  1.25, 10.00, false,  8, 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAACAAAAAgCAYAAABzenr0AAAAbUlEQVR42u2XOQ7AIAwE/bb8jR+nB4kuygUI21Nssa1nKmvXjnLaZOpPpu7tgi7LeIGHRSLgnxJR8FeJSPijRDT8JpEBv0hgBGpSJGCZ8B4JSEACCAF9QoSA+gCikiFKKaKWI4YJYpohxqn7PG+xWhVrzMUgdwAAAABJRU5ErkJggg=='),
	('llama3.1:8b',        'Llama 3.1 8B',    NULL,  NULL, true,   5, 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAACAAAAAgCAYAAABzenr0AAAAbUlEQVR42u2XOQ7AIAwE/d90vCA/B4kuygUI21Nssa1nKmvXjnLaZOpPpu7tgi7LeIGHRSLgnxJR8FeJSPijRDT8JpEBv0hgBGpSJGCZ8B4JSEACCAF9QoSA+gCikiFKKaKWI4YJYpohxqn7PG830J1NqsJMjwAAAABJRU5ErkJggg=='),
	('qwen2.5-coder:14b',  '',                NULL,  NULL, true,   2,
		'data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciLz4=')
ON CONFLICT (id) DO UPDATE SET
	name = EXCLUDED.name, image = EXCLUDED.image, price_in = EXCLUDED.price_in,
	price_out = EXCLUDED.price_out, ollama = EXCLUDED.ollama, weight = EXCLUDED.weight;

-- Create or update an Open WebUI model entry. p_image becomes
-- meta.profile_image_url (Open WebUI stores data: URLs there).
DROP FUNCTION IF EXISTS mock.add_model(text, text);
CREATE OR REPLACE FUNCTION mock.add_model(p_id text, p_name text, p_image text DEFAULT NULL)
RETURNS text LANGUAGE sql AS $$
	INSERT INTO model (id, name, meta, created_at, updated_at)
	VALUES (
		p_id, p_name,
		json_build_object('profile_image_url', p_image, 'description', NULL)::text,
		extract(epoch FROM now())::bigint, extract(epoch FROM now())::bigint
	)
	ON CONFLICT (id) DO UPDATE SET
		name = EXCLUDED.name, meta = EXCLUDED.meta, updated_at = EXCLUDED.updated_at;
	SELECT p_id;
$$;

CREATE OR REPLACE FUNCTION mock.add_user(p_id text, p_name text DEFAULT NULL, p_email text DEFAULT NULL)
RETURNS text LANGUAGE sql AS $$
	INSERT INTO "user" (id, name, email, created_at, updated_at)
	VALUES (
		p_id,
		COALESCE(p_name, p_id),
		COALESCE(p_email, p_id || '@example.test'),
		extract(epoch FROM now())::bigint,
		extract(epoch FROM now())::bigint
	)
	ON CONFLICT (id) DO NOTHING;
	SELECT p_id;
$$;

-- Insert one assistant message (plus the user prompt that precedes it, as Open
-- WebUI would). Creates the user and chat on demand. Pass p_usage to store an
-- exact payload, e.g. to exercise provider aliases or malformed values.
CREATE OR REPLACE FUNCTION mock.add_message(
	p_model  text,
	p_user   text        DEFAULT 'u-01',
	p_input  bigint      DEFAULT 1000,
	p_output bigint      DEFAULT 250,
	p_cost   numeric     DEFAULT NULL,
	p_at     timestamptz DEFAULT now(),
	p_chat   text        DEFAULT NULL,
	p_usage  json        DEFAULT NULL
) RETURNS text LANGUAGE plpgsql AS $$
DECLARE
	v_chat  text   := COALESCE(p_chat, 'c-' || COALESCE(p_user, 'anon') || '-adhoc');
	v_ts    bigint := extract(epoch FROM p_at)::bigint;
	v_id    text   := v_chat || '-' || gen_random_uuid();
	v_usage json   := COALESCE(p_usage, json_strip_nulls(json_build_object(
		'input_tokens',  p_input,
		'output_tokens', p_output,
		'total_tokens',  p_input + p_output,
		'cost',          p_cost
	)));
BEGIN
	IF p_user IS NOT NULL THEN
		PERFORM mock.add_user(p_user);
	END IF;

	INSERT INTO chat (id, user_id, title, created_at, updated_at)
	VALUES (v_chat, COALESCE(p_user, ''), 'Mock chat ' || v_chat, v_ts, v_ts)
	ON CONFLICT (id) DO UPDATE SET updated_at = GREATEST(chat.updated_at, EXCLUDED.updated_at);

	INSERT INTO chat_message (id, chat_id, user_id, role, content, created_at, updated_at)
	VALUES (v_id || '-q', v_chat, p_user, 'user', 'mock prompt', v_ts - 5, v_ts - 5);

	INSERT INTO chat_message (id, chat_id, user_id, role, parent_id, content, model_id, usage, created_at, updated_at)
	VALUES (v_id, v_chat, p_user, 'assistant', v_id || '-q', 'mock reply', p_model, v_usage, v_ts, v_ts);

	RETURN v_id;
END;
$$;

-- Remove all mock and Open WebUI rows.
CREATE OR REPLACE FUNCTION mock.reset() RETURNS void LANGUAGE sql AS $$
	TRUNCATE chat_message, chat, model, "user";
$$;

-- Generate a deterministic, realistic-looking history ending now. Returns the
-- number of assistant messages inserted. Data is appended; call mock.reset()
-- first for a clean slate.
--
-- The mix intentionally covers the edge cases the tracker must handle:
--   * canonical usage with cost (most rows)
--   * Ollama-style rows: canonical tokens + native aliases, no cost
--   * legacy alias-only rows (prompt_tokens / completion_tokens)
--   * non-numeric cost values (must count as 0)
--   * NULL model_id, and models without a (named) model table entry
--   * user-role messages without usage (must be ignored)
--   * long-tailed chat lengths, and zero-cost chats on local models
CREATE OR REPLACE FUNCTION mock.seed(
	p_days    int   DEFAULT 90,
	p_users   int   DEFAULT 12,
	p_per_day int   DEFAULT 120,
	p_seed    float DEFAULT 0.42
) RETURNS int LANGUAGE plpgsql AS $$
DECLARE
	names  text[] := ARRAY['Alice Andersen','Bjørn Berg','Chen Wei','Dana Diaz','Emeka Eze',
		'Fatima Farah','Gustav Grieg','Hana Hoshino','Ines Iglesias','Jonas Jensen',
		'Kari Knutsen','Liam Lee','Maya Mehta','Nils Nygaard','Olivia Ortiz','Priya Patel'];
	models text[];
	cum    int[];
	total_weight int;
	day_start timestamptz;
	n int;
	inserted int := 0;
	uid text;
	chat text;
	m record;
	r float;
	pick int;
	tin bigint;
	tout bigint;
	cost numeric;
	v_at timestamptz;
	usage json;
	model_id text;
BEGIN
	PERFORM setseed(p_seed);
	PERFORM mock.add_model(id, name, image) FROM mock.model WHERE name IS NOT NULL;

	SELECT array_agg(id ORDER BY id), sum(weight)
	INTO models, total_weight FROM mock.model;
	SELECT array_agg(s ORDER BY id) INTO cum
	FROM (SELECT id, sum(weight) OVER (ORDER BY id) AS s FROM mock.model) w;

	FOR i IN 1..p_users LOOP
		PERFORM mock.add_user(
			format('u-%s', lpad(i::text, 2, '0')),
			COALESCE(names[i], format('User %s', i)),
			format('user%s@example.test', i));
	END LOOP;

	FOR d IN REVERSE p_days - 1 .. 0 LOOP
		day_start := date_trunc('day', now()) - make_interval(days => d);
		n := round(p_per_day
			* CASE WHEN extract(isodow FROM day_start) >= 6 THEN 0.3 ELSE 1.0 END
			* (0.7 + random() * 0.6));

		FOR j IN 1..n LOOP
			-- Skew towards the first users and towards office hours.
			uid  := format('u-%s', lpad((1 + floor(p_users * random() ^ 2))::int::text, 2, '0'));
			-- Chats live within a day; a few long ones and many short ones.
			chat := format('c-%s-%s-%s', uid, d, floor(random() ^ 3 * 6)::int);
			v_at := day_start + make_interval(
				hours => CASE WHEN random() < 0.8 THEN 8 + floor(random() * 10) ELSE floor(random() * 24) END::int,
				secs  => floor(random() * 3600));
			IF v_at > now() THEN
				v_at := now() - make_interval(secs => floor(random() * 3600));
			END IF;

			-- Chats mostly stay on one model, picked (weighted) from the chat id.
			pick := 1 + CASE WHEN random() < 0.85
				THEN abs(hashtext(chat)) % total_weight
				ELSE floor(random() * total_weight)::int END;
			SELECT mm.* INTO m FROM mock.model mm
			WHERE mm.id = models[(SELECT min(k) FROM generate_subscripts(cum, 1) k WHERE cum[k] >= pick)];

			tin  := (200 + floor(random() ^ 3 * 30000))::bigint;
			tout := (50 + floor(random() ^ 2 * 2500))::bigint;
			cost := CASE WHEN m.price_in IS NULL THEN NULL
				ELSE round((tin * m.price_in + tout * m.price_out) / 1e6, 6) END;
			model_id := m.id;
			r := random();

			IF m.ollama THEN
				usage := json_build_object(
					'input_tokens', tin, 'output_tokens', tout, 'total_tokens', tin + tout,
					'prompt_eval_count', tin, 'eval_count', tout);
			ELSIF r < 0.03 THEN
				usage := json_build_object('prompt_tokens', tin, 'completion_tokens', tout, 'cost', cost);
			ELSIF r < 0.04 THEN
				usage := json_build_object('input_tokens', tin, 'output_tokens', tout,
					'total_tokens', tin + tout, 'cost', cost::text);
			ELSE
				usage := json_build_object(
					'input_tokens', tin, 'output_tokens', tout, 'total_tokens', tin + tout,
					'cost', cost, 'is_byok', random() < 0.1,
					'cost_details', json_build_object('upstream_inference_cost', round(cost * 0.64, 6)));
			END IF;

			IF random() < 0.01 THEN
				model_id := NULL;
			END IF;

			PERFORM mock.add_message(model_id, uid, p_at => v_at, p_chat => chat, p_usage => usage);
			inserted := inserted + 1;
		END LOOP;
	END LOOP;

	RETURN inserted;
END;
$$;
