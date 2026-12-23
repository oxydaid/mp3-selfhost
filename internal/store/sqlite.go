// Package store mengimplementasikan track.Repository dengan SQLite.
package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"musik/internal/track"
)

type SQLite struct{ db *sql.DB }

func Open(path string) (*SQLite, error) {
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // SQLite: satu penulis; menghindari SQLITE_BUSY
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS tracks (
		id               INTEGER PRIMARY KEY AUTOINCREMENT,
		title            TEXT    NOT NULL,
		artist           TEXT    NOT NULL DEFAULT '',
		album            TEXT    NOT NULL DEFAULT '',
		filename         TEXT    NOT NULL UNIQUE,
		size_bytes       INTEGER NOT NULL,
		duration_seconds INTEGER,
		created_at       TEXT    NOT NULL,
		updated_at       TEXT    NOT NULL
	)`)
	if err != nil {
		db.Close()
		return nil, err
	}
	if err := addMissingColumns(db); err != nil {
		db.Close()
		return nil, err
	}
	return &SQLite{db}, nil
}

// addMissingColumns memigrasi database lama yang dibuat sebelum kolom artist/album ada.
func addMissingColumns(db *sql.DB) error {
	for _, col := range []string{"artist", "album"} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('tracks') WHERE name = ?`, col).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			if _, err := db.Exec(`ALTER TABLE tracks ADD COLUMN ` + col + ` TEXT NOT NULL DEFAULT ''`); err != nil {
				return err
			}
		}
	}
	return nil
}

const columns = `id, title, artist, album, filename, size_bytes, COALESCE(duration_seconds, 0), created_at, updated_at`
const searchWhere = `(title LIKE ?1 ESCAPE '\' OR artist LIKE ?1 ESCAPE '\' OR album LIKE ?1 ESCAPE '\')`

func (s *SQLite) Close() error { return s.db.Close() }

func (s *SQLite) Create(ctx context.Context, t *track.Track) error {
	now := time.Now().UTC()
	var dur any
	if t.DurationSeconds > 0 {
		dur = t.DurationSeconds
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO tracks (title, artist, album, filename, size_bytes, duration_seconds, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		t.Title, t.Artist, t.Album, t.Filename, t.SizeBytes, dur, now.Format(time.RFC3339), now.Format(time.RFC3339))
	if err != nil {
		return err
	}
	t.ID, _ = res.LastInsertId()
	t.CreatedAt, t.UpdatedAt = now, now
	return nil
}

func (s *SQLite) List(ctx context.Context, query string, limit, offset int) ([]track.Track, int, error) {
	like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(query) + "%"
	var total int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM tracks WHERE `+searchWhere, like).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+columns+` FROM tracks WHERE `+searchWhere+` ORDER BY id DESC LIMIT ?2 OFFSET ?3`,
		like, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []track.Track
	for rows.Next() {
		t, err := scan(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, t)
	}
	return out, total, rows.Err()
}

func (s *SQLite) UpdateTitle(ctx context.Context, id int64, title string) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE tracks SET title = ?, updated_at = ? WHERE id = ?`,
		title, time.Now().UTC().Format(time.RFC3339), id)
	return affected(res, err)
}

func (s *SQLite) Delete(ctx context.Context, id int64) (string, error) {
	var name string
	err := s.db.QueryRowContext(ctx, `DELETE FROM tracks WHERE id = ? RETURNING filename`, id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", track.ErrNotFound
	}
	return name, err
}

func (s *SQLite) ByFilename(ctx context.Context, filename string) (track.Track, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+columns+` FROM tracks WHERE filename = ?`, filename)
	t, err := scan(row)
	if errors.Is(err, sql.ErrNoRows) {
		return t, track.ErrNotFound
	}
	return t, err
}

type scanner interface{ Scan(...any) error }

func scan(r scanner) (track.Track, error) {
	var t track.Track
	var created, updated string
	err := r.Scan(&t.ID, &t.Title, &t.Artist, &t.Album, &t.Filename, &t.SizeBytes, &t.DurationSeconds, &created, &updated)
	t.CreatedAt, _ = time.Parse(time.RFC3339, created)
	t.UpdatedAt, _ = time.Parse(time.RFC3339, updated)
	return t, err
}

func affected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return track.ErrNotFound
	}
	return nil
}
