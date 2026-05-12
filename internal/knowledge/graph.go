package knowledge

import (
	"crypto/sha1"
	"fmt"
	"sort"
	"strings"

	"retrafull/internal/search"
)

type EvidenceNode struct {
	ID            string
	Source        string
	URL           string
	Title         string
	Content       string
	Relationships []string
	Score         float64
}

type EvidenceGraph struct {
	Nodes map[string]EvidenceNode
	Edges map[string][]string
}

func BuildGraph(docs []search.Document) EvidenceGraph {
	nodes := map[string]EvidenceNode{}
	edges := map[string][]string{}

	for _, d := range docs {
		id := makeID(d.URL + "|" + d.Title)
		nodes[id] = EvidenceNode{
			ID:      id,
			Source:  d.Source,
			URL:     d.URL,
			Title:   d.Title,
			Content: d.Content,
			Score:   d.Score,
		}
	}

	ids := make([]string, 0, len(nodes))
	for id := range nodes {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	for i := 0; i < len(ids); i++ {
		for j := i + 1; j < len(ids); j++ {
			a := nodes[ids[i]]
			b := nodes[ids[j]]
			if related(a, b) {
				edges[a.ID] = append(edges[a.ID], b.ID)
				edges[b.ID] = append(edges[b.ID], a.ID)
			}
		}
	}

	for id, node := range nodes {
		node.Relationships = edges[id]
		nodes[id] = node
	}

	return EvidenceGraph{Nodes: nodes, Edges: edges}
}

func related(a, b EvidenceNode) bool {
	if a.Source == b.Source && a.Source != "" {
		return true
	}
	ta := strings.ToLower(a.Title)
	tb := strings.ToLower(b.Title)
	for _, w := range strings.Fields(ta) {
		if len(w) > 4 && strings.Contains(tb, w) {
			return true
		}
	}
	return false
}

func makeID(s string) string {
	h := sha1.Sum([]byte(s))
	return fmt.Sprintf("evi_%x", h[:6])
}
