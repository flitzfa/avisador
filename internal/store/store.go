// Package store abre la base SQLite única (compartida con whatsmeow) y migra el esquema de la app.
package store

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

type Store struct{ db *sql.DB }

var uriEscape = strings.NewReplacer("%", "%25", "?", "%3F", "#", "%23", " ", "%20")

// DSN arma el DSN global para una ruta de archivo.
func DSN(path string) string {
	return "file:" + uriEscape.Replace(filepath.ToSlash(path)) +
		"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_txlock=immediate"
}

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", DSN(path))
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrando la base: %w", err)
	}
	return s, nil
}

func (s *Store) DB() *sql.DB  { return s.db }
func (s *Store) Close() error { return s.db.Close() }

// migrations[i] lleva el esquema de la versión i a i+1.
var migrations = []string{`
CREATE TABLE settings(key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE users(id INTEGER PRIMARY KEY, name TEXT NOT NULL, phone TEXT NOT NULL UNIQUE, is_owner INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL);
CREATE TABLE commands(id INTEGER PRIMARY KEY, name TEXT NOT NULL, trigger TEXT NOT NULL UNIQUE, match TEXT NOT NULL, enabled INTEGER NOT NULL, scope TEXT NOT NULL, allow_all INTEGER NOT NULL, created_at TEXT NOT NULL);
CREATE TABLE command_allow(command_id INTEGER NOT NULL REFERENCES commands(id) ON DELETE CASCADE, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, PRIMARY KEY(command_id, user_id));
CREATE TABLE schedules(id INTEGER PRIMARY KEY, name TEXT NOT NULL, enabled INTEGER NOT NULL, spec TEXT NOT NULL, target_jid TEXT NOT NULL, target_name TEXT NOT NULL, next_run_at TEXT, created_at TEXT NOT NULL);
CREATE TABLE steps(id INTEGER PRIMARY KEY, owner_kind TEXT NOT NULL, owner_id INTEGER NOT NULL, position INTEGER NOT NULL, kind TEXT NOT NULL, config TEXT NOT NULL);
`}

func (s *Store) migrate() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS schema_version(version INTEGER NOT NULL)`); err != nil {
		return err
	}
	var v int
	err := s.db.QueryRow(`SELECT COALESCE(MAX(version),0) FROM schema_version`).Scan(&v)
	if err != nil {
		return err
	}
	for ; v < len(migrations); v++ {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[v]); err != nil {
			tx.Rollback()
			return err
		}
		if _, err := tx.Exec(`INSERT INTO schema_version(version) VALUES(?)`, v+1); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
