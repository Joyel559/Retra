package tools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"retrafull/internal/core"
)

type summaryCapable interface {
	Summarize(ctx context.Context, query string, docs []core.SearchResult) (string, error)
}

type DuckTool struct {
	engine core.SearchEngine
	limit  int
}

func NewDuckTool(engine core.SearchEngine, limit int) *DuckTool {
	if limit <= 0 {
		limit = 5
	}
	return &DuckTool{engine: engine, limit: limit}
}

func (t *DuckTool) Name() string { return "duckduckgo_search" }

func (t *DuckTool) Execute(ctx context.Context, input map[string]string) (string, error) {
	query := input["query"]
	effectiveLimit := t.limit
	if isFreshnessQuery(query) {
		query = fmt.Sprintf("%s today %s", query, time.Now().Format("2006-01-02"))
		effectiveLimit = t.limit + 2
	} else {
		// For non-time-sensitive queries, search wider.
		effectiveLimit = t.limit + 3
	}
	if effectiveLimit > 10 {
		effectiveLimit = 10
	}
	res, err := t.engine.Search(ctx, query, effectiveLimit)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for i, r := range res {
		fmt.Fprintf(&b, "%d) %s\nURL: %s\nScore: %.2f\nSnippet: %s\n\n", i+1, r.Title, r.URL, r.Score, r.Snippet)
	}
	if s, ok := t.engine.(summaryCapable); ok {
		summary, err := s.Summarize(ctx, query, res)
		if err == nil && summary != "" {
			b.WriteString("Summary:\n")
			b.WriteString(summary)
			b.WriteString("\n")
		}
	}
	return b.String(), nil
}

func isFreshnessQuery(q string) bool {
	s := strings.ToLower(strings.TrimSpace(q))
	keywords := []string{"today", "now", "current", "latest", "live", "recent", "new", "weather", "news", "events"}
	for _, k := range keywords {
		if strings.Contains(s, k) {
			return true
		}
	}
	return false
}
