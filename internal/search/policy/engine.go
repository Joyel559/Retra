package policy

import (
	"strings"

	qclass "retrafull/internal/search/query"
)

type RetrievalPolicy struct {
	Mode              string
	MaxSources        int
	MaxIterations     int
	UseCache          bool
	StrictFreshness   bool
	SemanticRerankTop int
	NeedContradiction bool
}

type Engine struct{}

func NewEngine() *Engine { return &Engine{} }

func (e *Engine) Decide(q qclass.QueryContext) RetrievalPolicy {
	p := RetrievalPolicy{
		Mode:              "quick",
		MaxSources:        3,
		MaxIterations:     1,
		UseCache:          true,
		StrictFreshness:   false,
		SemanticRerankTop: 6,
		NeedContradiction: false,
	}

	if strings.EqualFold(q.Freshness, "high") {
		p.StrictFreshness = true
		p.UseCache = false
		p.MaxSources = 4
	}

	switch strings.ToLower(q.Intent) {
	case "research":
		p.Mode = "research"
		p.MaxSources = 6
		p.MaxIterations = 3
		p.SemanticRerankTop = 10
		p.NeedContradiction = true
	case "breaking news":
		p.Mode = "deep"
		p.MaxSources = 5
		p.MaxIterations = 2
		p.NeedContradiction = true
	case "comparison", "opinion":
		p.Mode = "deep"
		p.MaxSources = 5
		p.MaxIterations = 2
		p.NeedContradiction = true
	case "coding", "debugging":
		p.Mode = "deep"
		p.MaxSources = 5
		p.MaxIterations = 2
		p.SemanticRerankTop = 12
	}

	if len(q.Sources) > 0 && p.MaxSources > len(q.Sources) {
		p.MaxSources = len(q.Sources)
	}
	return p
}
