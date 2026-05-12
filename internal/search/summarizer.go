package search

import (
	"context"
	"fmt"
	"strings"

	"retrafull/internal/core"
)

type ExtractiveSummarizer struct{}

func NewExtractiveSummarizer() *ExtractiveSummarizer { return &ExtractiveSummarizer{} }

func (s *ExtractiveSummarizer) Summarize(_ context.Context, query string, docs []core.SearchResult) (string, error) {
	if len(docs) == 0 {
		return "No results found.", nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Search summary for: %s\n", query)
	for i, d := range docs {
		if i >= 5 {
			break
		}
		fmt.Fprintf(&b, "%d. %s\nURL: %s\nSnippet: %s\n\n", i+1, d.Title, d.URL, d.Snippet)
	}
	return b.String(), nil
}
