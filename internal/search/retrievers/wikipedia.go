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

type WikipediaRetriever struct {
	httpClient *http.Client
	limit      int
}

func NewWikipediaRetriever(limit int) *WikipediaRetriever {
	if limit <= 0 {
		limit = 5
	}
	return &WikipediaRetriever{httpClient: &http.Client{Timeout: 10 * time.Second}, limit: limit}
}

func (r *WikipediaRetriever) Name() string { return "wikipedia" }

func (r *WikipediaRetriever) Search(ctx context.Context, query string) ([]search.Document, error) {
	endpoint := "https://en.wikipedia.org/w/api.php?action=query&list=search&format=json&srlimit=" + fmt.Sprintf("%d", r.limit) + "&srsearch=" + url.QueryEscape(query)
	var payload struct {
		Query struct {
			Search []struct {
				Title   string `json:"title"`
				Snippet string `json:"snippet"`
				TS      string `json:"timestamp"`
			} `json:"search"`
		} `json:"query"`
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
			return fmt.Errorf("wikipedia status %d", resp.StatusCode)
		}
		return json.NewDecoder(resp.Body).Decode(&payload)
	})
	if err != nil {
		return nil, err
	}

	docs := make([]search.Document, 0, len(payload.Query.Search))
	for i, s := range payload.Query.Search {
		t, _ := time.Parse(time.RFC3339, s.TS)
		docs = append(docs, search.Document{
			ID:          fmt.Sprintf("wiki_%d", i),
			Title:       s.Title,
			URL:         "https://en.wikipedia.org/wiki/" + url.PathEscape(s.Title),
			Source:      "wikipedia",
			Snippet:     s.Snippet,
			PublishedAt: t,
		})
	}
	return docs, nil
}
