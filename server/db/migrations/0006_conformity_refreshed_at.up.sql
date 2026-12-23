-- Records when the conformity data was collected. Each refresh sets it anew.

DROP MATERIALIZED VIEW mat_conformity;

CREATE MATERIALIZED VIEW mat_conformity AS
SELECT *, now() AS refreshed_at
FROM vw_conformity;

CREATE UNIQUE INDEX mat_conformity_unique_idx ON mat_conformity (id);
CREATE INDEX mat_conformity_alter_time_idx ON mat_conformity (alter_time);
CREATE INDEX mat_conformity_success_idx ON mat_conformity (success);
CREATE INDEX mat_conformity_status_idx ON mat_conformity (status);
CREATE INDEX mat_conformity_true_count_idx ON mat_conformity (true_count);
CREATE INDEX mat_conformity_false_count_idx ON mat_conformity (false_count);
CREATE INDEX mat_conformity_changed_count_idx ON mat_conformity (changed_count);
CREATE INDEX mat_conformity_unchanged_count_idx ON mat_conformity (unchanged_count);
