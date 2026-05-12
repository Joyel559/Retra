package research

import (
	"context"
	"fmt"
	"strings"
)

type Iteration struct {
	Step              int
	Query             string
	Retrieved         int
	AverageScore      float64
	Sufficient        bool
	MissingSignalHint string
}

type Report struct {
	Iterations []Iteration
	FinalQuery string
}

type Loop struct{}

func NewLoop() *Loop { return &Loop{} }

func (l *Loop) ShouldContinue(iter int, maxIter int, scores []float64) (bool, string) {
	if iter >= maxIter {
		return false, "max_iterations_reached"
	}
	if len(scores) == 0 {
		return true, "no_results"
	}
	topN := 3
	if len(scores) < topN {
		topN = len(scores)
	}
	avg := 0.0
	for i := 0; i < topN; i++ {
		avg += scores[i]
	}
	avg = avg / float64(topN)
	if avg < 2.2 {
		return true, "weak_evidence"
	}
	return false, "sufficient_evidence"
}

func (l *Loop) RefineQuery(base string, reason string, iter int) string {
	switch reason {
	case "no_results":
		return base + " overview"
	case "weak_evidence":
		if iter%2 == 0 {
			return base + " latest reliable sources"
		}
		return base + " official documentation analysis"
	default:
		return base
	}
}

func (l *Loop) Record(ctx context.Context, report *Report, step int, query string, scores []float64, sufficient bool, hint string) {
	_ = ctx
	avg := 0.0
	for _, s := range scores {
		avg += s
	}
	if len(scores) > 0 {
		avg = avg / float64(len(scores))
	}
	report.Iterations = append(report.Iterations, Iteration{
		Step:              step,
		Query:             query,
		Retrieved:         len(scores),
		AverageScore:      avg,
		Sufficient:        sufficient,
		MissingSignalHint: hint,
	})
	report.FinalQuery = query
}

func FormatReport(r Report) string {
	var b strings.Builder
	for _, it := range r.Iterations {
		fmt.Fprintf(&b, "iter=%d query=%q retrieved=%d avg=%.3f sufficient=%t hint=%s\n",
			it.Step, it.Query, it.Retrieved, it.AverageScore, it.Sufficient, it.MissingSignalHint)
	}
	return strings.TrimSpace(b.String())
}
