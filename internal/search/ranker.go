package search

import (
	"sort"
	"strings"

	"retrafull/internal/core"
)

type KeywordRanker struct{}

func NewKeywordRanker() *KeywordRanker { return &KeywordRanker{} }

func (r *KeywordRanker) Rank(query string, docs []core.SearchResult) []core.SearchResult {
	terms := strings.Fields(strings.ToLower(query))
	for i := range docs {
		hay := strings.ToLower(docs[i].Title + " " + docs[i].Snippet + " " + docs[i].Content)
		score := 0.0
		for _, t := range terms {
			if t == "" {
				continue
			}
			if strings.Contains(hay, t) {
				score += 1.0
			}
		}
		docs[i].Score = score
	}
	sort.SliceStable(docs, func(i, j int) bool {
		return docs[i].Score > docs[j].Score
	})
	return docs
}
