// Package storage persists channels and settings in SQLite.
package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	_ "modernc.org/sqlite" // pure-Go SQLite driver, no CGO needed

	"github.com/maxdachevsky/go-vacancy-bot/internal/domain"
)

// ErrExists is returned when the channel is already monitored.
var ErrExists = errors.New("channel already exists")

const schema = `
CREATE TABLE IF NOT EXISTS channels (
	id          INTEGER PRIMARY KEY,
	access_hash INTEGER NOT NULL,
	username    TEXT    NOT NULL UNIQUE COLLATE NOCASE,
	title       TEXT    NOT NULL,
	last_msg_id INTEGER NOT NULL DEFAULT 0,
	created_at  TEXT    NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS settings (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);`

// Store is a SQLite-backed storage.
type Store struct {
	db *sql.DB
}

// Open opens (and migrates) the database at path.
func Open(path string) (*Store, error) {
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// A single connection avoids "database is locked" errors for this small workload.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return &Store{db: db}, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// AddChannel stores a channel. It returns ErrExists if it is already there.
func (s *Store) AddChannel(ctx context.Context, c domain.Channel) error {
	res, err := s.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO channels (id, access_hash, username, title, last_msg_id)
		 VALUES (?, ?, ?, ?, ?)`,
		c.ID, c.AccessHash, c.Username, c.Title, c.LastMsgID)
	if err != nil {
		return fmt.Errorf("insert channel: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrExists
	}
	return nil
}

// RemoveChannel deletes a channel by username and reports whether it existed.
func (s *Store) RemoveChannel(ctx context.Context, username string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM channels WHERE username = ?`, username)
	if err != nil {
		return false, fmt.Errorf("delete channel: %w", err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// ListChannels returns all monitored channels.
func (s *Store) ListChannels(ctx context.Context) ([]domain.Channel, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, access_hash, username, title, last_msg_id FROM channels ORDER BY username`)
	if err != nil {
		return nil, fmt.Errorf("list channels: %w", err)
	}
	defer rows.Close()

	var out []domain.Channel
	for rows.Next() {
		var c domain.Channel
		if err := rows.Scan(&c.ID, &c.AccessHash, &c.Username, &c.Title, &c.LastMsgID); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// UpdateLastMsgID moves the channel cursor forward.
func (s *Store) UpdateLastMsgID(ctx context.Context, channelID int64, msgID int) error {
	_, err := s.db.ExecContext(ctx, `UPDATE channels SET last_msg_id = ? WHERE id = ?`, msgID, channelID)
	if err != nil {
		return fmt.Errorf("update cursor: %w", err)
	}
	return nil
}

// SetSetting upserts a key/value pair.
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO settings (key, value) VALUES (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	if err != nil {
		return fmt.Errorf("set setting: %w", err)
	}
	return nil
}

// GetSetting returns the value for key; ok is false if it is not set.
func (s *Store) GetSetting(ctx context.Context, key string) (value string, ok bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("get setting: %w", err)
	}
	return value, true, nil
}
