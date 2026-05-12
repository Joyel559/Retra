package knowledge

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	_ "modernc.org/sqlite"

	"retrafull/internal/search"
)

type KnowledgeCache interface {
	Put(ctx context.Context, query string, docs []search.Document, ttl time.Duration) error
	Get(ctx context.Context, query string) ([]search.Document, bool, error)
}

type SQLiteCache struct {
	db *sql.DB
}

func NewSQLiteCache(path string) (*SQLiteCache, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	c := &SQLiteCache{db: db}
	if err := c.migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return c, nil
}

func (c *SQLiteCache) migrate(ctx context.Context) error {
	_, err := c.db.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS knowledge_cache (
  query TEXT PRIMARY KEY,
  docs_json TEXT NOT NULL,
  created_at DATETIME NOT NULL,
  expires_at DATETIME NOT NULL
);`)
	return err
}

func (c *SQLiteCache) Put(ctx context.Context, query string, docs []search.Document, ttl time.Duration) error {
	if ttl <= 0 {
		ttl = 30 * time.Minute
	}
	b, err := json.Marshal(docs)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	expires := now.Add(ttl)
	_, err = c.db.ExecContext(ctx, `
INSERT INTO knowledge_cache(query, docs_json, created_at, expires_at)
VALUES (?, ?, ?, ?)
ON CONFLICT(query) DO UPDATE SET
  docs_json=excluded.docs_json,
  created_at=excluded.created_at,
  expires_at=excluded.expires_at`, query, string(b), now.Format(time.RFC3339), expires.Format(time.RFC3339))
	return err
}

func (c *SQLiteCache) Get(ctx context.Context, query string) ([]search.Document, bool, error) {
	var raw, exp string
	err := c.db.QueryRowContext(ctx, `SELECT docs_json, expires_at FROM knowledge_cache WHERE query=?`, query).Scan(&raw, &exp)
	if err == sql.ErrNoRows {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	expTime, err := time.Parse(time.RFC3339, exp)
	if err != nil || time.Now().UTC().After(expTime) {
		return nil, false, nil
	}
	var docs []search.Document
	if err := json.Unmarshal([]byte(raw), &docs); err != nil {
		return nil, false, err
	}
	return docs, true, nil
}

func (c *SQLiteCache) Close() error { return c.db.Close() }
