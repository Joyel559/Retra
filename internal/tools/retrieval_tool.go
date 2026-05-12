package tools

import (
	"context"
	"fmt"
	"strings"

	"retrafull/internal/compression"
	"retrafull/internal/knowledge"
	"retrafull/internal/search"
)

type RetrievalTool struct {
	orchestrator *search.SearchOrchestrator
	compressor   *compression.Compressor
}

func NewRetrievalTool(orchestrator *search.SearchOrchestrator, compressor *compression.Compressor) *RetrievalTool {
	return &RetrievalTool{orchestrator: orchestrator, compressor: compressor}
}

func (t *RetrievalTool) Name() string { return "retrieval_orchestrator" }

func (t *RetrievalTool) Execute(ctx context.Context, input map[string]string) (string, error) {
	query := input["query"]
	report, err := t.orchestrator.Retrieve(ctx, query)
	if err != nil {
		return "", err
	}
	graph := knowledge.BuildGraph(report.Documents)
	compressed := t.compressor.Compress(report.QueryContext.ExpandedQuery, report.Documents)
	hier := compression.BuildHierarchical(report.Documents, 4)
	contradictions := knowledge.DetectContradictions(report.Documents)
	fusion := knowledge.FuseSources(report.Documents)

	var b strings.Builder
	fmt.Fprintf(&b, "[QUERY_CLASSIFIER] intent=%s freshness=%s mode=%s\n", report.QueryContext.Intent, report.QueryContext.Freshness, report.QueryContext.Mode)
	fmt.Fprintf(&b, "[ROUTER] sources=%s policy_mode=%s max_sources=%d max_iter=%d strict_freshness=%t\n",
		strings.Join(report.QueryContext.Sources, ","), report.Policy.Mode, report.Policy.MaxSources, report.Policy.MaxIterations, report.Policy.StrictFreshness)
	fmt.Fprintf(&b, "[RETRIEVERS] partial_errors=%d cache=%t\n", len(report.Errors), report.FromCache)
	fmt.Fprintf(&b, "[DEDUPE] docs=%d\n", len(report.Documents))
	fmt.Fprintf(&b, "[GRAPH] nodes=%d edges=%d contradictions=%d\n", len(graph.Nodes), len(graph.Edges), len(contradictions))
	fmt.Fprintf(&b, "[RESEARCH_LOOP]\n%s\n", report.ResearchTrace)
	fmt.Fprintf(&b, "[TIMING] total_ms=%d\n\n", report.TimingsMS["total"])

	b.WriteString("[COMPRESSED_EVIDENCE]\n")
	for i, blk := range compressed.Blocks {
		if i >= 8 {
			break
		}
		fmt.Fprintf(&b, "%d) %s\nSource: %s\nURL: %s\nScore: %.3f\nEvidence: %s\n\n", i+1, blk.Title, blk.Source, blk.URL, blk.Score, blk.Evidence)
	}
	fmt.Fprintf(&b, "Compression Summary: %s\n\n", compressed.Summary)
	fmt.Fprintf(&b, "[COMPRESSOR] clusters=%d blocks=%d\n", len(hier.Clusters), len(compressed.Blocks))

	b.WriteString("[SOURCE_FUSION]\n")
	for i, it := range fusion {
		if i >= 6 {
			break
		}
		fmt.Fprintf(&b, "%d) [%s] %s | %s\n", i+1, it.Category, it.Source, it.Title)
	}
	b.WriteString("\n")

	b.WriteString("[RANK_BREAKDOWN]\n")
	for i, d := range report.Documents {
		if i >= 5 {
			break
		}
		id := d.ID
		if id == "" {
			id = d.URL
		}
		sb := report.ScoreBreakdown[id]
		fmt.Fprintf(&b, "%d) %s | final=%.3f lexical=%.2f auth=%.2f recency=%.2f trust=%.2f depth=%.2f\n",
			i+1, d.Title, sb.Final, sb.Lexical, sb.Authority, sb.Recency, sb.SourceTrust, sb.ContentDepth)
	}
	b.WriteString("\n[TRUST]\n")
	for i, d := range report.Documents {
		if i >= 5 {
			break
		}
		profile := ""
		if d.Metadata != nil {
			profile = d.Metadata["trust_profile"]
		}
		fmt.Fprintf(&b, "%d) %s | source=%s trust_profile=%s\n", i+1, d.Title, d.Source, profile)
	}

	return b.String(), nil
}
