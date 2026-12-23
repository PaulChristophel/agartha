-- Adds the minions that the conformity views left out: those whose latest highstate returned
-- errors instead of states, and those without any highstate.

DROP MATERIALIZED VIEW mat_conformity;
DROP VIEW vw_conformity;

CREATE VIEW vw_conformity AS
WITH eligible AS (
	SELECT minion_id
	FROM conformity_minion_ids()
),
latest AS (
	SELECT
		eligible.minion_id AS id,
		highstate.alter_time,
		highstate.id IS NOT NULL AS has_highstate,
		CASE
			WHEN jsonb_typeof(highstate.return) = 'object' THEN highstate.return
			ELSE '{}'::jsonb
		END AS return
	FROM eligible
		LEFT JOIN vw_salt_highstates AS highstate
			ON highstate.id = eligible.minion_id
	-- The cache can list a minion both as "id" and as "id:suffix". Returns only use one of them.
	WHERE highstate.id IS NOT NULL
		OR position(':' IN eligible.minion_id) = 0
		OR split_part(eligible.minion_id, ':', 1) NOT IN (SELECT minion_id FROM eligible)
),
counted AS (
	SELECT
		latest.id,
		latest.alter_time,
		latest.has_highstate,
		counts.*
	FROM latest
		CROSS JOIN LATERAL (
			SELECT
				COUNT(*) AS state_count,
				COUNT(*) FILTER (WHERE result_value = true) AS true_count,
				COUNT(*) FILTER (WHERE result_value = false) AS false_count,
				COUNT(*) FILTER (WHERE result_value = true AND changes_value <> '{}'::jsonb) AS changed_count,
				COUNT(*) FILTER (WHERE result_value = true AND changes_value = '{}'::jsonb) AS unchanged_count
			FROM (
				SELECT
					(item.value ->> 'result')::boolean AS result_value,
					item.value -> 'changes' AS changes_value
				FROM jsonb_each(latest.return) AS item(key, value)
			) AS results
		) AS counts
)
SELECT
	id,
	alter_time,
	(state_count > 0 AND false_count = 0)::boolean AS success,
	true_count,
	false_count,
	changed_count,
	unchanged_count,
	CASE
		WHEN NOT has_highstate THEN 'no_highstate'
		WHEN state_count = 0 THEN 'failed_to_run'
		WHEN false_count > 0 THEN 'non_conforming'
		ELSE 'conforming'
	END AS status
FROM counted;

CREATE MATERIALIZED VIEW mat_conformity AS
SELECT *
FROM vw_conformity;

CREATE UNIQUE INDEX mat_conformity_unique_idx ON mat_conformity (id);
CREATE INDEX mat_conformity_alter_time_idx ON mat_conformity (alter_time);
CREATE INDEX mat_conformity_success_idx ON mat_conformity (success);
CREATE INDEX mat_conformity_status_idx ON mat_conformity (status);
CREATE INDEX mat_conformity_true_count_idx ON mat_conformity (true_count);
CREATE INDEX mat_conformity_false_count_idx ON mat_conformity (false_count);
CREATE INDEX mat_conformity_changed_count_idx ON mat_conformity (changed_count);
CREATE INDEX mat_conformity_unchanged_count_idx ON mat_conformity (unchanged_count);
