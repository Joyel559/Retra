package tools

import (
	"context"
	"fmt"
	"strings"

	"retrafull/internal/core"
)

type MemoryRecallTool struct {
	store core.MemoryStore
	limit int
}

func NewMemoryRecallTool(store core.MemoryStore, limit int) *MemoryRecallTool {
	if limit <= 0 {
		limit = 5
	}
	return &MemoryRecallTool{store: store, limit: limit}
}

func (t *MemoryRecallTool) Name() string { return "memory_recall" }

func (t *MemoryRecallTool) Execute(ctx context.Context, input map[string]string) (string, error) {
	sessionID := input["session_id"]
	query := input["query"]
	recs, err := t.store.Recall(ctx, sessionID, query, t.limit)
	if err != nil {
		return "", err
	}
	if len(recs) == 0 {
		return "No memory matches.", nil
	}
	var b strings.Builder
	for i, r := range recs {
		fmt.Fprintf(&b, "%d) [%s] %s\n", i+1, r.CreatedAt.Format("2006-01-02"), r.Content)
	}
	return b.String(), nil
}
