package storage

import (
	"fmt"
	"time"
)

// Additive views reuse the existing records store, keeping old experiment IDs and
// JSON contracts intact and avoiding a second evidence/history database.
func (s *Store) Migrate() error {
	tx, e := s.DB.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("CREATE TABLE IF NOT EXISTS schema_migrations(version INTEGER PRIMARY KEY, applied TEXT NOT NULL)"); e != nil {
		return e
	}
	var n int
	if e = tx.QueryRow("SELECT count(*) FROM schema_migrations WHERE version=2").Scan(&n); e != nil {
		return e
	}
	if n == 0 {
		if _, e = tx.Exec("CREATE INDEX IF NOT EXISTS records_kind_created ON records(kind,created DESC)"); e != nil {
			return e
		}
		kinds := map[string]string{"research_catalogue": "method", "experiment_types": "experiment_type", "experiment_dependencies": "dependency", "parser_profiles": "parser_profile", "parser_comparisons": "parser_comparison", "research_sources": "research_source", "evidence_records": "evidence", "method_compatibility": "compatibility", "test_environments": "environment", "experiment_runs": "experiment", "result_metrics": "metric", "field_measurements": "field_measurement"}
		for view, kind := range kinds {
			if _, e = tx.Exec(fmt.Sprintf("CREATE VIEW IF NOT EXISTS %s AS SELECT id,created AS updated,body AS metadata FROM records WHERE kind='%s'", view, kind)); e != nil {
				return e
			}
		}
		if _, e = tx.Exec(`CREATE VIEW IF NOT EXISTS trial_records AS SELECT r.id||'/'||json_extract(t.value,'$.Number') AS id,r.id AS experiment_id,t.value AS metadata FROM records r,json_each(r.body,'$.Trials') t WHERE r.kind='experiment';CREATE VIEW IF NOT EXISTS captured_artifacts AS SELECT json_extract(a.value,'$.ID') AS id,r.id AS experiment_id,a.value AS metadata FROM records r,json_each(r.body,'$.Artifacts') a WHERE r.kind='experiment';`); e != nil {
			return e
		}
		if _, e = tx.Exec("INSERT INTO schema_migrations(version,applied) VALUES(2,?)", time.Now().UTC().Format(time.RFC3339Nano)); e != nil {
			return e
		}
	}
	return tx.Commit()
}
