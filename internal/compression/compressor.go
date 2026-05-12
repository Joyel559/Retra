package compression

import (
	"fmt"
	"sort"
	"strings"

	"retrafull/internal/search"
)

type Block struct {
	Title    string
	Source   string
	URL      string
	Evidence string
	Score    float64
}

type Result struct {
	Blocks  []Block
	Summary string
}

type Compressor struct {
	MaxBlocks int
}

func NewCompressor(maxBlocks int) *Compressor {
	if maxBlocks <= 0 {
		maxBlocks = 8
	}
	return &Compressor{MaxBlocks: maxBlocks}
}

func (c *Compressor) Compress(query string, docs []search.Document) Result {
	dedup := dedupeByURLAndTitle(docs)
	sort.SliceStable(dedup, func(i, j int) bool { return dedup[i].Score > dedup[j].Score })
	if len(dedup) > c.MaxBlocks {
		dedup = dedup[:c.MaxBlocks]
	}

	blocks := make([]Block, 0, len(dedup))
	for _, d := range dedup {
		evidence := extractImportant(d)
		blocks = append(blocks, Block{
			Title:    d.Title,
			Source:   d.Source,
			URL:      d.URL,
			Evidence: evidence,
			Score:    d.Score,
		})
	}

	summary := "Insufficient evidence."
	if len(blocks) > 0 {
		summary = fmt.Sprintf("Collected %d evidence blocks for query: %s", len(blocks), query)
	}

	return Result{Blocks: blocks, Summary: summary}
}

func dedupeByURLAndTitle(docs []search.Document) []search.Document {
	seen := map[string]struct{}{}
	out := make([]search.Document, 0, len(docs))
	for _, d := range docs {
		key := strings.ToLower(strings.TrimSpace(d.URL))
		if key == "" {
			key = strings.ToLower(strings.TrimSpace(d.Title))
		}
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, d)
	}
	return out
}

func extractImportant(d search.Document) string {
	base := d.Snippet
	if strings.TrimSpace(base) == "" {
		base = d.Content
	}
	base = strings.Join(strings.Fields(base), " ")
	if len(base) > 320 {
		base = base[:320] + "..."
	}
	return base
}
