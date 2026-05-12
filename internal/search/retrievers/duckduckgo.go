package retrievers

import (
	"context"
	"fmt"
	"time"

	"retrafull/internal/search"
)

type DuckDuckGoRetriever struct {
	engine *search.DuckDuckGoEngine
	limit  int
}

func NewDuckDuckGoRetriever(engine *search.DuckDuckGoEngine, limit int) *DuckDuckGoRetriever {
	if limit <= 0 {
		limit = 8
	}
	return &DuckDuckGoRetriever{engine: engine, limit: limit}
}

func (r *DuckDuckGoRetriever) Name() string { return "duckduckgo" }

func (r *DuckDuckGoRetriever) Search(ctx context.Context, query string) ([]search.Document, error) {
	res, err := r.engine.Search(ctx, query, r.limit)
	if err != nil {
		return nil, err
	}
	docs := make([]search.Document, 0, len(res))
	for i, s := range res {
		docs = append(docs, search.Document{
			ID:          fmt.Sprintf("ddg_%d_%d", time.Now().UnixNano(), i),
			Title:       s.Title,
			URL:         s.URL,
			Source:      "duckduckgo",
			Content:     s.Content,
			Snippet:     s.Snippet,
			PublishedAt: s.FetchedAt,
			Metadata:    map[string]string{"query": s.SourceQuery},
		})
	}
	return docs, nil
}
