package retrievers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"retrafull/internal/search"
	"retrafull/pkg/retry"
)

type HackerNewsRetriever struct {
	httpClient *http.Client
	limit      int
}

func NewHackerNewsRetriever(limit int) *HackerNewsRetriever {
	if limit <= 0 {
		limit = 6
	}
	return &HackerNewsRetriever{httpClient: &http.Client{Timeout: 10 * time.Second}, limit: limit}
}

func (r *HackerNewsRetriever) Name() string { return "hackernews" }

func (r *HackerNewsRetriever) Search(ctx context.Context, query string) ([]search.Document, error) {
	endpoint := "https://hn.algolia.com/api/v1/search?query=" + url.QueryEscape(query) + fmt.Sprintf("&tags=story&hitsPerPage=%d", r.limit)
	var payload struct {
		Hits []struct {
			Title     string `json:"title"`
			URL       string `json:"url"`
			CreatedAt string `json:"created_at"`
			Points    int    `json:"points"`
			Author    string `json:"author"`
		} `json:"hits"`
	}

	err := retry.Do(ctx, 2, 200*time.Millisecond, func() error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return err
		}
		resp, err := r.httpClient.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			return fmt.Errorf("hn status %d", resp.StatusCode)
		}
		return json.NewDecoder(resp.Body).Decode(&payload)
	})
	if err != nil {
		return nil, err
	}

	docs := make([]search.Document, 0, len(payload.Hits))
	for i, h := range payload.Hits {
		t, _ := time.Parse(time.RFC3339, h.CreatedAt)
		docs = append(docs, search.Document{
			ID:          fmt.Sprintf("hn_%d", i),
			Title:       h.Title,
			URL:         h.URL,
			Source:      "hackernews",
			Snippet:     fmt.Sprintf("HN story by %s (%d points)", h.Author, h.Points),
			PublishedAt: t,
			Metadata: map[string]string{
				"author": fmt.Sprintf("%s", h.Author),
				"points": fmt.Sprintf("%d", h.Points),
			},
		})
	}
	return docs, nil
}
