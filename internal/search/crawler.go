package search

import (
	"context"
	"io"
	"net/http"
	"sync"
	"time"

	"retrafull/internal/core"
)

type Crawler struct {
	httpClient *http.Client
	workers    int
}

func NewCrawler(workers int, timeout time.Duration) *Crawler {
	if workers < 1 {
		workers = 4
	}
	return &Crawler{
		httpClient: &http.Client{Timeout: timeout},
		workers:    workers,
	}
}

func (c *Crawler) FetchAll(ctx context.Context, in []core.SearchResult) []core.SearchResult {
	jobs := make(chan core.SearchResult)
	out := make(chan core.SearchResult)
	var wg sync.WaitGroup

	for i := 0; i < c.workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for item := range jobs {
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, item.URL, nil)
				if err != nil {
					continue
				}
				resp, err := c.httpClient.Do(req)
				if err != nil {
					continue
				}
				b, _ := io.ReadAll(io.LimitReader(resp.Body, 2_000_000))
				resp.Body.Close()
				if resp.StatusCode >= 300 {
					continue
				}
				item.Content = ToMarkdownSnippet(ExtractTextHTML(b), 4000)
				out <- item
			}
		}()
	}

	go func() {
		for _, item := range in {
			select {
			case <-ctx.Done():
				break
			case jobs <- item:
			}
		}
		close(jobs)
		wg.Wait()
		close(out)
	}()

	results := make([]core.SearchResult, 0, len(in))
	for r := range out {
		results = append(results, r)
	}
	return results
}
