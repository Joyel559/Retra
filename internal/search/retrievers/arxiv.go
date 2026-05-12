package retrievers

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"retrafull/internal/search"
	"retrafull/pkg/retry"
)

type ArxivRetriever struct {
	httpClient *http.Client
	limit      int
}

func NewArxivRetriever(limit int) *ArxivRetriever {
	if limit <= 0 {
		limit = 5
	}
	return &ArxivRetriever{httpClient: &http.Client{Timeout: 12 * time.Second}, limit: limit}
}

func (r *ArxivRetriever) Name() string { return "arxiv" }

func (r *ArxivRetriever) Search(ctx context.Context, query string) ([]search.Document, error) {
	endpoint := "https://export.arxiv.org/api/query?search_query=all:" + url.QueryEscape(query) + fmt.Sprintf("&start=0&max_results=%d", r.limit)
	var body []byte
	err := retry.Do(ctx, 2, 300*time.Millisecond, func() error {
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
			return fmt.Errorf("arxiv status %d", resp.StatusCode)
		}
		body, err = io.ReadAll(resp.Body)
		return err
	})
	if err != nil {
		return nil, err
	}

	var feed struct {
		Entries []struct {
			Title     string `xml:"title"`
			Summary   string `xml:"summary"`
			ID        string `xml:"id"`
			Published string `xml:"published"`
		} `xml:"entry"`
	}
	if err := xml.Unmarshal(body, &feed); err != nil {
		return nil, err
	}

	docs := make([]search.Document, 0, len(feed.Entries))
	for i, e := range feed.Entries {
		t, _ := time.Parse(time.RFC3339, strings.TrimSpace(e.Published))
		docs = append(docs, search.Document{
			ID:          fmt.Sprintf("arxiv_%d", i),
			Title:       strings.TrimSpace(e.Title),
			URL:         strings.TrimSpace(e.ID),
			Source:      "arxiv",
			Snippet:     strings.TrimSpace(e.Summary),
			PublishedAt: t,
		})
	}
	return docs, nil
}
