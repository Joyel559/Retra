package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"retrafull/internal/core"
)

type Store struct {
	db *sql.DB
}

func New(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate(ctx context.Context) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS memory_entries (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			session_id TEXT NOT NULL,
			role TEXT NOT NULL,
			content TEXT NOT NULL,
			keywords TEXT NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS memory_fts USING fts5(
			content,
			keywords,
			session_id UNINDEXED,
			content='memory_entries',
			content_rowid='id'
		);`,
		`CREATE TRIGGER IF NOT EXISTS memory_ai AFTER INSERT ON memory_entries BEGIN
			INSERT INTO memory_fts(rowid, content, keywords, session_id)
			VALUES (new.id, new.content, new.keywords, new.session_id);
		END;`,
		`CREATE TRIGGER IF NOT EXISTS memory_ad AFTER DELETE ON memory_entries BEGIN
			INSERT INTO memory_fts(memory_fts, rowid, content, keywords, session_id)
			VALUES('delete', old.id, old.content, old.keywords, old.session_id);
		END;`,
		`CREATE TRIGGER IF NOT EXISTS memory_au AFTER UPDATE ON memory_entries BEGIN
			INSERT INTO memory_fts(memory_fts, rowid, content, keywords, session_id)
			VALUES('delete', old.id, old.content, old.keywords, old.session_id);
			INSERT INTO memory_fts(rowid, content, keywords, session_id)
			VALUES (new.id, new.content, new.keywords, new.session_id);
		END;`,
	}
	for _, ssql := range stmts {
		if _, err := s.db.ExecContext(ctx, ssql); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) Store(ctx context.Context, rec core.MemoryRecord) error {
	if rec.Keywords == "" {
		rec.Keywords = keywords(rec.Content)
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO memory_entries(session_id, role, content, keywords) VALUES(?,?,?,?)`,
		rec.SessionID, rec.Role, rec.Content, rec.Keywords,
	)
	return err
}

func (s *Store) Recall(ctx context.Context, sessionID, query string, limit int) ([]core.MemoryRecord, error) {
	if limit <= 0 {
		limit = 8
	}
	q := strings.TrimSpace(query)
	if q == "" {
		q = "*"
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.id, m.session_id, m.role, m.content, m.keywords, m.created_at,
		       bm25(memory_fts) AS rank
		FROM memory_fts
		JOIN memory_entries m ON m.id = memory_fts.rowid
		WHERE m.session_id = ? AND memory_fts MATCH ?
		LIMIT ?
	`, sessionID, ftsQuery(q), limit*3)
	if err != nil {
		return s.recentFallback(ctx, sessionID, limit)
	}
	defer rows.Close()

	out := make([]core.MemoryRecord, 0, limit)
	for rows.Next() {
		var r core.MemoryRecord
		var ts string
		var rank float64
		if err := rows.Scan(&r.ID, &r.SessionID, &r.Role, &r.Content, &r.Keywords, &ts, &rank); err != nil {
			continue
		}
		r.CreatedAt = parseTimestamp(ts)
		ageHours := time.Since(r.CreatedAt).Hours()
		recencyBoost := 1.0 / (1.0 + ageHours/24.0)
		r.Score = (-rank) + recencyBoost
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if len(out) > limit {
		out = out[:limit]
	}
	if len(out) == 0 {
		return s.recentFallback(ctx, sessionID, limit)
	}
	return out, nil
}

func (s *Store) recentFallback(ctx context.Context, sessionID string, limit int) ([]core.MemoryRecord, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, session_id, role, content, keywords, created_at
		FROM memory_entries WHERE session_id = ?
		ORDER BY id DESC LIMIT ?`, sessionID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []core.MemoryRecord
	for rows.Next() {
		var r core.MemoryRecord
		var ts string
		if err := rows.Scan(&r.ID, &r.SessionID, &r.Role, &r.Content, &r.Keywords, &ts); err != nil {
			continue
		}
		r.CreatedAt = parseTimestamp(ts)
		out = append(out, r)
	}
	return out, nil
}

func parseTimestamp(ts string) time.Time {
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02 15:04:05Z07:00",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, ts); err == nil {
			return t
		}
	}
	return time.Time{}
}

func keywords(text string) string {
	tokens := strings.Fields(strings.ToLower(text))
	uniq := map[string]struct{}{}
	out := make([]string, 0, 16)
	for _, t := range tokens {
		t = strings.Trim(t, " .,!?;:\"'()[]{}")
		if len(t) < 3 {
			continue
		}
		if _, ok := uniq[t]; ok {
			continue
		}
		uniq[t] = struct{}{}
		out = append(out, t)
		if len(out) >= 24 {
			break
		}
	}
	return strings.Join(out, " ")
}

func ftsQuery(q string) string {
	parts := strings.Fields(strings.ToLower(q))
	if len(parts) == 0 {
		return "*"
	}
	for i := range parts {
		parts[i] = fmt.Sprintf("%s*", strings.Trim(parts[i], " .,!?;:\"'()[]{}"))
	}
	return strings.Join(parts, " OR ")
}
