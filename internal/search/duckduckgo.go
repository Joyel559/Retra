package search

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"

	"retrafull/internal/config"
	"retrafull/internal/core"
)

type DuckDuckGoEngine struct {
	httpClient *http.Client
	crawler    *Crawler
	ranker     core.Ranker
	summarizer core.Summarizer
	cfg        config.SearchConfig
}

func NewDuckDuckGo(cfg config.SearchConfig) *DuckDuckGoEngine {
	timeout := time.Duration(cfg.TimeoutSec) * time.Second
	return &DuckDuckGoEngine{
		httpClient: &http.Client{Timeout: timeout},
		crawler:    NewCrawler(cfg.Workers, timeout),
		ranker:     NewKeywordRanker(),
		summarizer: NewExtractiveSummarizer(),
		cfg:        cfg,
	}
}

func (e *DuckDuckGoEngine) WithAIReranking(llm core.LLMClient) *DuckDuckGoEngine {
	e.ranker = NewAIReranker(llm, NewKeywordRanker())
	return e
}

func (e *DuckDuckGoEngine) WithAISummarization(llm core.LLMClient) *DuckDuckGoEngine {
	e.summarizer = NewAISummarizer(llm, NewExtractiveSummarizer())
	return e
}

func (e *DuckDuckGoEngine) Search(ctx context.Context, query string, limit int) ([]core.SearchResult, error) {
	if limit <= 0 {
		limit = e.cfg.MaxResults
	}
	seed, err := e.scrapeResults(ctx, query, limit*3)
	if err != nil {
		return nil, err
	}
	fetched := e.crawler.FetchAll(ctx, seed)
	ranked := e.ranker.Rank(query, fetched)
	if len(ranked) > limit {
		ranked = ranked[:limit]
	}
	return ranked, nil
}

func (e *DuckDuckGoEngine) Summarize(ctx context.Context, query string, docs []core.SearchResult) (string, error) {
	return e.summarizer.Summarize(ctx, query, docs)
}

func (e *DuckDuckGoEngine) scrapeResults(ctx context.Context, query string, limit int) ([]core.SearchResult, error) {
	endpoint := "https://duckduckgo.com/html/?q=" + url.QueryEscape(query)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; retrafull/1.0)")
	resp, err := e.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("duckduckgo status %d: %s", resp.StatusCode, string(b))
	}
	root, err := html.Parse(resp.Body)
	if err != nil {
		return nil, err
	}
	items := collectResults(root)
	if len(items) > limit {
		items = items[:limit]
	}
	for i := range items {
		items[i].SourceQuery = query
		items[i].FetchedAt = time.Now().UTC()
	}
	return items, nil
}

func collectResults(root *html.Node) []core.SearchResult {
	results := make([]core.SearchResult, 0, 16)
	seen := map[string]struct{}{}
	var f func(*html.Node)
	f = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			href := attr(n, "href")
			cls := attr(n, "class")
			title := strings.TrimSpace(nodeText(n))
			if title != "" && href != "" && (strings.Contains(cls, "result__a") || strings.HasPrefix(href, "http")) {
				u := cleanURL(href)
				if u != "" {
					if _, ok := seen[u]; !ok {
						seen[u] = struct{}{}
						results = append(results, core.SearchResult{Title: title, URL: u, Snippet: title})
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			f(c)
		}
	}
	f(root)
	return results
}

func cleanURL(href string) string {
	u, err := url.Parse(href)
	if err != nil {
		return ""
	}
	if u.Scheme == "http" || u.Scheme == "https" {
		return u.String()
	}
	q := u.Query().Get("uddg")
	if q != "" {
		d, err := url.QueryUnescape(q)
		if err == nil && (strings.HasPrefix(d, "http://") || strings.HasPrefix(d, "https://")) {
			return d
		}
	}
	return ""
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func nodeText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		if x.Type == html.TextNode {
			b.WriteString(x.Data)
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}
