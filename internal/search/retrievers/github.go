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

type GitHubRetriever struct {
	httpClient *http.Client
	limit      int
}

func NewGitHubRetriever(limit int) *GitHubRetriever {
	if limit <= 0 {
		limit = 6
	}
	return &GitHubRetriever{httpClient: &http.Client{Timeout: 10 * time.Second}, limit: limit}
}

func (r *GitHubRetriever) Name() string { return "github" }

func (r *GitHubRetriever) Search(ctx context.Context, query string) ([]search.Document, error) {
	endpoint := "https://api.github.com/search/repositories?q=" + url.QueryEscape(query) + fmt.Sprintf("&per_page=%d", r.limit)
	var payload struct {
		Items []struct {
			FullName    string    `json:"full_name"`
			HTMLURL     string    `json:"html_url"`
			Description string    `json:"description"`
			Stars       int       `json:"stargazers_count"`
			UpdatedAt   time.Time `json:"updated_at"`
		} `json:"items"`
	}

	err := retry.Do(ctx, 2, 250*time.Millisecond, func() error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("User-Agent", "retrafull/1.0")
		resp, err := r.httpClient.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			return fmt.Errorf("github status %d", resp.StatusCode)
		}
		return json.NewDecoder(resp.Body).Decode(&payload)
	})
	if err != nil {
		return nil, err
	}

	docs := make([]search.Document, 0, len(payload.Items))
	for i, it := range payload.Items {
		docs = append(docs, search.Document{
			ID:          fmt.Sprintf("gh_%d", i),
			Title:       it.FullName,
			URL:         it.HTMLURL,
			Source:      "github",
			Snippet:     it.Description,
			PublishedAt: it.UpdatedAt,
			Metadata: map[string]string{
				"stars": fmt.Sprintf("%d", it.Stars),
			},
		})
	}
	return docs, nil
}
