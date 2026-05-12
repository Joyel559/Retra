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

type RedditRetriever struct {
	httpClient *http.Client
	limit      int
}

func NewRedditRetriever(limit int) *RedditRetriever {
	if limit <= 0 {
		limit = 6
	}
	return &RedditRetriever{httpClient: &http.Client{Timeout: 10 * time.Second}, limit: limit}
}

func (r *RedditRetriever) Name() string { return "reddit" }

func (r *RedditRetriever) Search(ctx context.Context, query string) ([]search.Document, error) {
	endpoint := "https://www.reddit.com/search.json?q=" + url.QueryEscape(query) + fmt.Sprintf("&limit=%d&sort=relevance&t=month", r.limit)
	var payload struct {
		Data struct {
			Children []struct {
				Data struct {
					Title     string  `json:"title"`
					Permalink string  `json:"permalink"`
					SelfText  string  `json:"selftext"`
					Subreddit string  `json:"subreddit"`
					Created   float64 `json:"created_utc"`
					Score     int     `json:"score"`
				} `json:"data"`
			} `json:"children"`
		} `json:"data"`
	}

	err := retry.Do(ctx, 2, 200*time.Millisecond, func() error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", "retrafull/1.0")
		resp, err := r.httpClient.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			return fmt.Errorf("reddit status %d", resp.StatusCode)
		}
		return json.NewDecoder(resp.Body).Decode(&payload)
	})
	if err != nil {
		return nil, err
	}

	docs := make([]search.Document, 0, len(payload.Data.Children))
	for i, c := range payload.Data.Children {
		d := c.Data
		t := time.Unix(int64(d.Created), 0).UTC()
		u := "https://www.reddit.com" + d.Permalink
		snip := d.SelfText
		if len(snip) > 220 {
			snip = snip[:220] + "..."
		}
		docs = append(docs, search.Document{
			ID:          fmt.Sprintf("reddit_%d", i),
			Title:       d.Title,
			URL:         u,
			Source:      "reddit",
			Snippet:     snip,
			PublishedAt: t,
			Metadata: map[string]string{
				"subreddit": d.Subreddit,
				"score":     fmt.Sprintf("%d", d.Score),
			},
		})
	}
	return docs, nil
}
