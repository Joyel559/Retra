package query

import (
	"strings"
)

type Classifier struct{}

func NewClassifier() *Classifier { return &Classifier{} }

type QueryContext struct {
	OriginalQuery string
	ExpandedQuery string
	Intent        string
	Freshness     string
	Sources       []string
	NeedMemory    bool
	Mode          string // quick | deep | research
}

func (c *Classifier) Classify(q string) QueryContext {
	s := strings.ToLower(strings.TrimSpace(q))
	ctx := QueryContext{
		OriginalQuery: q,
		ExpandedQuery: q,
		Intent:        "factual",
		Freshness:     "normal",
		Sources:       []string{"duckduckgo"},
		NeedMemory:    true,
		Mode:          "quick",
	}

	if hasAny(s, "today", "now", "latest", "recent", "live", "breaking") {
		ctx.Freshness = "high"
		ctx.NeedMemory = false
		ctx.ExpandedQuery = q + " latest update"
		ctx.Mode = "deep"
	}

	switch {
	case hasAny(s, "weather", "temperature", "forecast", "rain"):
		ctx.Intent = "local"
		ctx.Sources = []string{"weather", "duckduckgo"}
		ctx.Freshness = "high"
		ctx.NeedMemory = false
		ctx.Mode = "deep"
	case hasAny(s, "how to", "tutorial", "implement", "build", "debug", "error", "stack trace"):
		ctx.Intent = "coding"
		ctx.Sources = []string{"github", "duckduckgo", "hackernews"}
		ctx.Mode = "deep"
	case hasAny(s, "paper", "benchmark", "research", "study", "arxiv"):
		ctx.Intent = "research"
		ctx.Sources = []string{"arxiv", "wikipedia", "duckduckgo", "github"}
		ctx.Mode = "research"
	case hasAny(s, "compare", "vs", "difference"):
		ctx.Intent = "comparison"
		ctx.Sources = []string{"wikipedia", "duckduckgo", "reddit"}
		ctx.Mode = "deep"
	case hasAny(s, "opinion", "best", "thoughts", "community"):
		ctx.Intent = "opinion"
		ctx.Sources = []string{"reddit", "hackernews", "duckduckgo"}
		ctx.Mode = "deep"
	case hasAny(s, "news", "politics", "election", "event"):
		ctx.Intent = "breaking news"
		ctx.Sources = []string{"duckduckgo", "reddit", "hackernews", "wikipedia"}
		ctx.Freshness = "high"
		ctx.NeedMemory = false
		ctx.Mode = "research"
	case hasAny(s, "startup", "product", "launch", "funding"):
		ctx.Intent = "product"
		ctx.Sources = []string{"duckduckgo", "hackernews", "reddit", "github"}
		ctx.Mode = "deep"
	}

	if hasAny(s, "mode:quick") {
		ctx.Mode = "quick"
	} else if hasAny(s, "mode:deep") {
		ctx.Mode = "deep"
	} else if hasAny(s, "mode:research") {
		ctx.Mode = "research"
	}

	return ctx
}

func hasAny(s string, tokens ...string) bool {
	for _, t := range tokens {
		if strings.Contains(s, t) {
			return true
		}
	}
	return false
}
