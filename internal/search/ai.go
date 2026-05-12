package search

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"retrafull/internal/core"
)

type AIReranker struct {
	llm      core.LLMClient
	fallback core.Ranker
}

func NewAIReranker(llm core.LLMClient, fallback core.Ranker) *AIReranker {
	return &AIReranker{llm: llm, fallback: fallback}
}

func (r *AIReranker) Rank(query string, docs []core.SearchResult) []core.SearchResult {
	if len(docs) <= 1 || r.llm == nil {
		return r.fallback.Rank(query, docs)
	}
	base := r.fallback.Rank(query, docs)

	var b strings.Builder
	b.WriteString("Rank these search results by relevance for the query. Return JSON object with key 'order' as integer array of indices.\n")
	fmt.Fprintf(&b, "Query: %s\n", query)
	for i, d := range base {
		fmt.Fprintf(&b, "Index:%d\nTitle:%s\nSnippet:%s\n\n", i, d.Title, d.Snippet)
	}

	out, err := r.llm.Complete(context.Background(), []core.Message{{Role: core.RoleUser, Content: b.String()}})
	if err != nil {
		return base
	}
	order := parseOrder(out)
	if len(order) == 0 {
		return base
	}
	seen := map[int]struct{}{}
	ranked := make([]core.SearchResult, 0, len(base))
	for _, idx := range order {
		if idx < 0 || idx >= len(base) {
			continue
		}
		if _, ok := seen[idx]; ok {
			continue
		}
		seen[idx] = struct{}{}
		ranked = append(ranked, base[idx])
	}
	for i := range base {
		if _, ok := seen[i]; !ok {
			ranked = append(ranked, base[i])
		}
	}
	return ranked
}

type AISummarizer struct {
	llm      core.LLMClient
	fallback core.Summarizer
}

func NewAISummarizer(llm core.LLMClient, fallback core.Summarizer) *AISummarizer {
	return &AISummarizer{llm: llm, fallback: fallback}
}

func (s *AISummarizer) Summarize(ctx context.Context, query string, docs []core.SearchResult) (string, error) {
	if s.llm == nil || len(docs) == 0 {
		return s.fallback.Summarize(ctx, query, docs)
	}
	var b strings.Builder
	b.WriteString("Summarize web results into concise answer with bullet points and source URLs.\n")
	fmt.Fprintf(&b, "Query: %s\n", query)
	for i, d := range docs {
		if i >= 8 {
			break
		}
		fmt.Fprintf(&b, "Source %d\nTitle:%s\nURL:%s\nContent:%s\n\n", i+1, d.Title, d.URL, ToMarkdownSnippet(d.Content, 800))
	}
	out, err := s.llm.Complete(ctx, []core.Message{{Role: core.RoleUser, Content: b.String()}})
	if err != nil {
		return s.fallback.Summarize(ctx, query, docs)
	}
	return out, nil
}

func parseOrder(raw string) []int {
	start := strings.Index(raw, "[")
	end := strings.LastIndex(raw, "]")
	if start == -1 || end == -1 || end <= start {
		return nil
	}
	body := raw[start : end+1]
	var arr []int
	if err := json.Unmarshal([]byte(body), &arr); err == nil {
		return arr
	}
	parts := strings.Split(strings.Trim(body, "[]"), ",")
	for _, p := range parts {
		v, err := strconv.Atoi(strings.TrimSpace(p))
		if err == nil {
			arr = append(arr, v)
		}
	}
	return arr
}
