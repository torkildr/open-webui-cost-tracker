-- Fixtures for store_test.go. Expected values in the tests are derived from
-- these rows; change both together. Each mock.add_message also inserts a
-- user-role prompt without usage, which every query must ignore.

SELECT mock.add_user('u-a', 'Alice', 'alice@example.test');
SELECT mock.add_user('u-b', '', 'bob@example.test'); -- empty name: label falls back to email

INSERT INTO "group" (id, name) VALUES ('g-cost', 'cost'), ('g-cost-other', 'costing');
INSERT INTO group_member (id, group_id, user_id) VALUES ('gm-b', 'g-cost', 'u-b'), ('gm-a', 'g-cost-other', 'u-a');

-- Model names: claude-sonnet-4 has no entry (deleted), llama3.1:8b an empty name.
-- Images: gpt-4o has a 1x1 PNG, llama3.1:8b none.
SELECT mock.add_model('gpt-4o', 'GPT-4o',
	'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==');
SELECT mock.add_model('llama3.1:8b', '');
SELECT mock.add_model('gpt-4o-mini', 'Unused');
-- Meta that is not JSON must not break image lookups for other models.
INSERT INTO model (id, name, meta) VALUES ('broken', 'Broken', 'not json');

-- 2026-01-10, UTC hours as noted.
-- c1 (Alice): canonical usage, then alias-only usage (total resolves to 150).
SELECT mock.add_message('gpt-4o', 'u-a', 1000, 200, 0.50, '2026-01-10 12:00Z', 'c1');
SELECT mock.add_message('gpt-4o', 'u-a', p_at => '2026-01-10 13:00Z', p_chat => 'c1',
	p_usage => '{"prompt_tokens": 100, "completion_tokens": 50, "cost": 0.25}');

-- c2 (Bob): local model, no cost.
SELECT mock.add_message('llama3.1:8b', 'u-b', 300, 100, NULL, '2026-01-10 12:00Z', 'c2');

-- c3 (Bob): string cost counts as 0; NULL model is "unknown".
SELECT mock.add_message('gpt-4o', 'u-b', p_at => '2026-01-10 14:00Z', p_chat => 'c3',
	p_usage => '{"input_tokens": 10, "output_tokens": 5, "total_tokens": 15, "cost": "0.9"}');
SELECT mock.add_message(NULL, 'u-b', 20, 10, 0.10, '2026-01-10 15:00Z', 'c3');

-- c4 (Alice): 23:30 UTC is 2026-01-11 in Europe/Oslo; non-numeric input tokens count as 0.
SELECT mock.add_message('claude-sonnet-4', 'u-a', 2000, 500, 2.00, '2026-01-10 23:30Z', 'c4');
SELECT mock.add_message('claude-sonnet-4', 'u-a', p_at => '2026-01-10 16:00Z', p_chat => 'c4',
	p_usage => '{"input_tokens": "lots", "output_tokens": 7, "cost": 0.05}');

-- Outside the January range.
SELECT mock.add_message('gpt-4o', 'u-a', 1, 1, 100, '2025-12-01 12:00Z', 'c5');

-- March: one chat below the first cost edge and one above the last.
SELECT mock.add_message('gpt-4o', 'u-a', 1, 1, 0.00005, '2026-03-01 12:00Z', 'c6');
SELECT mock.add_message('gpt-4o', 'u-a', 1, 1, 5000, '2026-03-01 12:00Z', 'c7');
