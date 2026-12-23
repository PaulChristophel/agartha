DROP MATERIALIZED VIEW mat_conformity;
DROP VIEW vw_conformity;

CREATE VIEW vw_conformity AS
WITH normalized AS (
	SELECT
		vw_salt_highstates.id,
		vw_salt_highstates.alter_time,
		CASE
			WHEN jsonb_typeof(vw_salt_highstates.return) = 'object' THEN vw_salt_highstates.return
			ELSE '{}'::jsonb
		END AS return
	FROM vw_salt_highstates
		JOIN conformity_minion_ids() AS eligible
			ON eligible.minion_id = vw_salt_highstates.id
),
results AS (
	SELECT
		normalized.id,
		normalized.alter_time,
		((normalized.return -> item.key) ->> 'result')::boolean AS result_value,
		(normalized.return -> item.key) -> 'changes' AS changes_value
	FROM normalized
		CROSS JOIN LATERAL jsonb_each(normalized.return) item(key, value)
)
SELECT
	results.id,
	results.alter_time,
	(COUNT(*) FILTER (WHERE results.result_value = false) = 0)::boolean AS success,
	COUNT(*) FILTER (WHERE results.result_value = true) AS true_count,
	COUNT(*) FILTER (WHERE results.result_value = false) AS false_count,
	COUNT(*) FILTER (WHERE results.result_value = true AND results.changes_value <> '{}'::jsonb) AS changed_count,
	COUNT(*) FILTER (WHERE results.result_value = true AND results.changes_value = '{}'::jsonb) AS unchanged_count
FROM results
GROUP BY
	results.id,
	results.alter_time;

CREATE MATERIALIZED VIEW mat_conformity AS
SELECT *
FROM vw_conformity;

CREATE UNIQUE INDEX mat_conformity_unique_idx ON mat_conformity (id);
CREATE INDEX mat_conformity_alter_time_idx ON mat_conformity (alter_time);
CREATE INDEX mat_conformity_success_idx ON mat_conformity (success);
CREATE INDEX mat_conformity_true_count_idx ON mat_conformity (true_count);
CREATE INDEX mat_conformity_false_count_idx ON mat_conformity (false_count);
CREATE INDEX mat_conformity_changed_count_idx ON mat_conformity (changed_count);
CREATE INDEX mat_conformity_unchanged_count_idx ON mat_conformity (unchanged_count);
