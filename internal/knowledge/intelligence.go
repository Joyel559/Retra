package knowledge

import (
	"strings"

	"retrafull/internal/search"
)

type Contradiction struct {
	AID    string
	BID    string
	Reason string
}

type FusionItem struct {
	NodeID   string
	Category string // fact/opinion/speculation/research/sentiment
	Source   string
	Title    string
	Score    float64
	Snippet  string
}

func DetectContradictions(docs []search.Document) []Contradiction {
	out := []Contradiction{}
	for i := 0; i < len(docs); i++ {
		for j := i + 1; j < len(docs); j++ {
			a := strings.ToLower(docs[i].Title + " " + docs[i].Snippet)
			b := strings.ToLower(docs[j].Title + " " + docs[j].Snippet)
			if (strings.Contains(a, "increase") && strings.Contains(b, "decrease")) ||
				(strings.Contains(a, "better") && strings.Contains(b, "worse")) ||
				(strings.Contains(a, "wins") && strings.Contains(b, "loses")) {
				out = append(out, Contradiction{AID: docs[i].ID, BID: docs[j].ID, Reason: "opposing claims"})
			}
		}
	}
	return out
}

func FuseSources(docs []search.Document) []FusionItem {
	items := make([]FusionItem, 0, len(docs))
	for _, d := range docs {
		items = append(items, FusionItem{
			NodeID:   d.ID,
			Category: classify(d),
			Source:   d.Source,
			Title:    d.Title,
			Score:    d.Score,
			Snippet:  d.Snippet,
		})
	}
	return items
}

func classify(d search.Document) string {
	s := strings.ToLower(d.Source + " " + d.Title + " " + d.Snippet)
	switch {
	case strings.Contains(s, "arxiv") || strings.Contains(s, "paper") || d.Source == "arxiv":
		return "research"
	case d.Source == "reddit" || d.Source == "hackernews":
		if strings.Contains(s, "i think") || strings.Contains(s, "opinion") {
			return "opinion"
		}
		return "community sentiment"
	case strings.Contains(s, "rumor") || strings.Contains(s, "might") || strings.Contains(s, "possibly"):
		return "speculation"
	default:
		return "fact"
	}
}
