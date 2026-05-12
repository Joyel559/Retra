package ranking

import (
	"sort"
	"strconv"
	"strings"

	"retrafull/internal/freshness"
	"retrafull/internal/search"
	"retrafull/internal/semantic"
	"retrafull/internal/trust"
)

type Engine struct {
	freshness *freshness.Extractor
	trust     *trust.Calibrator
	semantic  *semantic.Reranker
}

func NewEngine() *Engine {
	return &Engine{
		freshness: freshness.NewExtractor(),
		trust:     trust.NewCalibrator(),
		semantic:  semantic.NewReranker(96),
	}
}

func (e *Engine) Rank(query string, docs []search.Document) ([]search.Document, map[string]search.ScoreBreakdown) {
	breakdowns := map[string]search.ScoreBreakdown{}
	terms := strings.Fields(strings.ToLower(query))
	filtered := make([]search.Document, 0, len(docs))

	for i := range docs {
		d := docs[i]
		fresh := e.freshness.Extract(d, inferFreshness(query))
		tr := e.trust.Evaluate(d)
		if tr.Suppressed {
			continue
		}
		if d.Metadata == nil {
			d.Metadata = map[string]string{}
		}
		d.Metadata["trust_profile"] = tr.SourceProfile
		d.Metadata["trust_domain"] = tr.Domain
		d.Metadata["freshness_method"] = fresh.Method
		d.Metadata["freshness_confidence"] = strconv.FormatFloat(fresh.Confidence, 'f', 3, 64)
		hay := strings.ToLower(d.Title + " " + d.Snippet + " " + d.Content)

		lexical := 0.0
		for _, t := range terms {
			if t != "" && strings.Contains(hay, t) {
				lexical += 1.0
			}
		}

		authority := authorityScore(d.Source)
		trustScore := tr.TrustScore
		contentDepth := contentDepthScore(d.Content)
		recency := fresh.RecencyScore + fresh.BreakingNewsWeight

		prelim := lexical + authority + recency + trustScore + contentDepth
		d.Score = prelim
		id := d.ID
		if id == "" {
			id = d.URL
		}
		breakdowns[id] = search.ScoreBreakdown{
			Lexical:      lexical,
			Authority:    authority,
			Recency:      recency,
			Semantic:     0,
			SourceTrust:  trustScore,
			ContentDepth: contentDepth,
			Final:        prelim,
		}
		filtered = append(filtered, d)
	}

	sort.SliceStable(filtered, func(i, j int) bool {
		if filtered[i].Score == filtered[j].Score {
			return filtered[i].URL < filtered[j].URL
		}
		return filtered[i].Score > filtered[j].Score
	})

	// semantic rerank top-k, deterministic fallback already in prelim sort
	filtered = e.semantic.RerankTopK(query, filtered, 10)
	for i := range filtered {
		id := filtered[i].ID
		if id == "" {
			id = filtered[i].URL
		}
		sb := breakdowns[id]
		if filtered[i].Metadata != nil {
			if simRaw, ok := filtered[i].Metadata["semantic_similarity"]; ok {
				if sim, err := strconv.ParseFloat(simRaw, 64); err == nil {
					sb.Semantic = sim * 0.9
				}
			}
		}
		sb.Final = filtered[i].Score
		breakdowns[id] = sb
	}

	return filtered, breakdowns
}

func authorityScore(source string) float64 {
	switch strings.ToLower(source) {
	case "arxiv":
		return 1.3
	case "wikipedia":
		return 1.1
	case "github":
		return 1.0
	case "hackernews":
		return 0.8
	case "reddit":
		return 0.7
	default:
		return 0.6
	}
}

func contentDepthScore(content string) float64 {
	n := len(strings.Fields(content))
	switch {
	case n > 800:
		return 1.0
	case n > 350:
		return 0.7
	case n > 120:
		return 0.45
	case n > 40:
		return 0.2
	default:
		return 0.05
	}
}

func inferFreshness(query string) string {
	q := strings.ToLower(query)
	if strings.Contains(q, "today") || strings.Contains(q, "now") || strings.Contains(q, "latest") || strings.Contains(q, "recent") || strings.Contains(q, "breaking") {
		return "high"
	}
	return "normal"
}
