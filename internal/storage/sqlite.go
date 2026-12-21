package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
	"time"
)

type Store struct{ DB *sql.DB }

var mirrors = map[string]string{"vpn_profile": "vpn_profiles", "vpn_session": "vpn_sessions", "vpn_capture": "vpn_capture_sessions", "vpn_experiment": "vpn_experiment_links"}

func Open(root string) (*Store, error) {
	if e := os.MkdirAll(root, 0700); e != nil {
		return nil, e
	}
	d, e := sql.Open("sqlite", filepath.Join(root, "medodpi.db"))
	if e != nil {
		return nil, e
	}
	d.SetMaxOpenConns(1)
	_, e = d.Exec(`PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000;CREATE TABLE IF NOT EXISTS settings(key TEXT PRIMARY KEY,value TEXT NOT NULL);CREATE TABLE IF NOT EXISTS records(kind TEXT,id TEXT,created TEXT,body TEXT,PRIMARY KEY(kind,id));`)
	if e != nil {
		d.Close()
		return nil, e
	}
	for _, name := range []string{"vpn_providers", "vpn_instances", "vpn_profiles", "vpn_interfaces", "vpn_sessions", "vpn_routes", "vpn_statistics", "vpn_capture_sessions", "vpn_experiment_links"} {
		if _, e = d.Exec("CREATE TABLE IF NOT EXISTS " + name + " (id TEXT PRIMARY KEY, updated TEXT NOT NULL, metadata TEXT NOT NULL)"); e != nil {
			d.Close()
			return nil, e
		}
	}
	store := &Store{d}
	if e = store.Migrate(); e != nil {
		d.Close()
		return nil, e
	}
	return store, nil
}

type Record struct {
	Kind, ID string
	Body     any
}

func (s *Store) Put(kind, id string, body any) error { return s.PutBatch([]Record{{kind, id, body}}) }
func (s *Store) PutBatch(records []Record) error {
	return s.PutBatchContext(context.Background(), records)
}

// PutBatchContext makes connection acquisition and the transaction cancellable.
// Existing callers retain PutBatch's original background-context behavior.
func (s *Store) PutBatchContext(ctx context.Context, records []Record) error {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	for _, record := range records {
		b, e := json.Marshal(record.Body)
		if e != nil {
			return e
		}
		now := time.Now().UTC().Format(time.RFC3339Nano)
		if _, e = tx.ExecContext(ctx, "INSERT OR REPLACE INTO records(kind,id,created,body) VALUES(?,?,?,?)", record.Kind, record.ID, now, string(b)); e != nil {
			return e
		}
		if table := mirrors[record.Kind]; table != "" {
			if _, e = tx.ExecContext(ctx, "INSERT OR REPLACE INTO "+table+"(id,updated,metadata) VALUES(?,?,?)", record.ID, now, string(b)); e != nil {
				return e
			}
		}
	}
	return tx.Commit()
}

func (s *Store) Get(kind, id string) (json.RawMessage, error) {
	var body string
	if err := s.DB.QueryRow("SELECT body FROM records WHERE kind=? AND id=?", kind, id).Scan(&body); err != nil {
		return nil, err
	}
	return json.RawMessage(body), nil
}

func (s *Store) Delete(kind, id string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("DELETE FROM records WHERE kind=? AND id=?", kind, id); err != nil {
		return err
	}
	if table := mirrors[kind]; table != "" {
		if _, err = tx.Exec("DELETE FROM "+table+" WHERE id=?", id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func (s *Store) List(kind string) ([]json.RawMessage, error) {
	rows, e := s.DB.Query("SELECT body FROM records WHERE kind=? ORDER BY julianday(created) DESC, rowid DESC LIMIT 1000", kind)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []json.RawMessage{}
	for rows.Next() {
		var b string
		if e = rows.Scan(&b); e != nil {
			return nil, e
		}
		out = append(out, json.RawMessage(b))
	}
	return out, rows.Err()
}

// ListSince returns all records of a kind created on or after since. Unlike
// List, this method has no UI page cap and is intended for bounded-time jobs
// such as selecting recent experiment measurements.
func (s *Store) ListSince(kind string, since time.Time) ([]json.RawMessage, error) {
	rows, e := s.DB.Query("SELECT body FROM records WHERE kind=? AND julianday(created)>=julianday(?) ORDER BY julianday(created) DESC, rowid DESC", kind, since.UTC().Format(time.RFC3339Nano))
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []json.RawMessage{}
	for rows.Next() {
		var b string
		if e = rows.Scan(&b); e != nil {
			return nil, e
		}
		out = append(out, json.RawMessage(b))
	}
	return out, rows.Err()
}
func (s *Store) Settings() map[string]string {
	out := map[string]string{}
	r, e := s.DB.Query("SELECT key,value FROM settings")
	if e != nil {
		return out
	}
	defer r.Close()
	for r.Next() {
		var k, v string
		if r.Scan(&k, &v) == nil {
			out[k] = v
		}
	}
	return out
}
func (s *Store) SaveSettings(v map[string]string) error {
	tx, e := s.DB.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	for k, x := range v {
		if _, e = tx.Exec("INSERT OR REPLACE INTO settings(key,value) VALUES(?,?)", k, x); e != nil {
			return e
		}
	}
	return tx.Commit()
}

// RecentBrowserObservations reads only the small count summaries, never whole
// capture reports or prior comparisons. Only verified passive runs qualify.
func (s *Store) RecentBrowserObservations(ctx context.Context, key string, since, before time.Time) ([]json.RawMessage, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT json_extract(body, '$.MethodObservations.Current') FROM records
  WHERE kind='experiment' AND json_valid(body) AND julianday(created)>=julianday(?)
  AND json_extract(body,'$.Execution')='LIVE_PASSIVE'
  AND json_extract(body,'$.Method') IN (12,13)
  AND json_extract(body,'$.Config.Browser.ObservationOnly')=1
  AND json_extract(body,'$.Live.Status')='COMPLETED'
  AND json_extract(body,'$.Live.Outcome.Validated')='UNCHANGED_TRAFFIC_OBSERVED'
  AND json_extract(body,'$.MethodObservations.PathKey')=?
  AND json_type(body,'$.MethodObservations.Current')='object'
  AND julianday(json_extract(body,'$.Ended'))>=julianday(?)
  AND julianday(json_extract(body,'$.Ended'))<julianday(?)`,
		since.UTC().Format(time.RFC3339Nano), key, since.UTC().Format(time.RFC3339Nano), before.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var summaries []json.RawMessage
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		summaries = append(summaries, json.RawMessage(raw))
	}
	return summaries, rows.Err()
}
