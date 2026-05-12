package search

import "time"

type Document struct {
	ID          string
	Title       string
	URL         string
	Source      string
	Content     string
	Snippet     string
	Score       float64
	PublishedAt time.Time
	Metadata    map[string]string
}

type QueryContext struct {
	OriginalQuery string
	ExpandedQuery string
	Intent        string
	Freshness     string
	Sources       []string
	NeedMemory    bool
}

type ScoreBreakdown struct {
	Lexical      float64
	Authority    float64
	Recency      float64
	Semantic     float64
	SourceTrust  float64
	ContentDepth float64
	Final        float64
}
