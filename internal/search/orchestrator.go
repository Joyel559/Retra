package search

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"retrafull/internal/research"
	spolicy "retrafull/internal/search/policy"
	qclass "retrafull/internal/search/query"
	"retrafull/pkg/retry"
)

type Retriever interface {
	Name() string
	Search(ctx context.Context, query string) ([]Document, error)
}

type Cache interface {
	Put(ctx context.Context, query string, docs []Document, ttl time.Duration) error
	Get(ctx context.Context, query string) ([]Document, bool, error)
}

type RetrievalReport struct {
	QueryContext   qclass.QueryContext
	Policy         spolicy.RetrievalPolicy
	Documents      []Document
	ScoreBreakdown map[string]ScoreBreakdown
	Errors         map[string]string
	FromCache      bool
	ResearchTrace  string
	TimingsMS      map[string]int64
}

type Ranker interface {
	Rank(query string, docs []Document) ([]Document, map[string]ScoreBreakdown)
}

type SearchOrchestrator struct {
	retrievers map[string]Retriever
	ranker     Ranker
	cache      Cache
	classifier *qclass.Classifier
	policy     *spolicy.Engine
	research   *research.Loop
	timeout    time.Duration
}

func NewSearchOrchestrator(
	retrievers []Retriever,
	ranker Ranker,
	cache Cache,
	classifier *qclass.Classifier,
	policyEngine *spolicy.Engine,
	researchLoop *research.Loop,
	timeout time.Duration,
) *SearchOrchestrator {
	m := map[string]Retriever{}
	for _, r := range retrievers {
		m[strings.ToLower(r.Name())] = r
	}
	if timeout <= 0 {
		timeout = 12 * time.Second
	}
	if policyEngine == nil {
		policyEngine = spolicy.NewEngine()
	}
	if researchLoop == nil {
		researchLoop = research.NewLoop()
	}
	return &SearchOrchestrator{
		retrievers: m,
		ranker:     ranker,
		cache:      cache,
		classifier: classifier,
		policy:     policyEngine,
		research:   researchLoop,
		timeout:    timeout,
	}
}

func (o *SearchOrchestrator) Retrieve(ctx context.Context, query string) (RetrievalReport, error) {
	start := time.Now()
	qc := o.classifier.Classify(query)
	pol := o.policy.Decide(qc)
	report := RetrievalReport{
		QueryContext:   qc,
		Policy:         pol,
		Errors:         map[string]string{},
		ScoreBreakdown: map[string]ScoreBreakdown{},
		TimingsMS:      map[string]int64{},
	}

	if o.cache != nil && pol.UseCache {
		if docs, ok, err := o.cache.Get(ctx, qc.ExpandedQuery); err == nil && ok {
			ranked, breakdown := o.ranker.Rank(qc.ExpandedQuery, docs)
			report.Documents = ranked
			report.ScoreBreakdown = breakdown
			report.FromCache = true
			report.TimingsMS["total"] = time.Since(start).Milliseconds()
			return report, nil
		}
	}

	ctx, cancel := context.WithTimeout(ctx, o.timeout)
	defer cancel()

	if pol.MaxSources > 0 && pol.MaxSources < len(qc.Sources) {
		qc.Sources = qc.Sources[:pol.MaxSources]
	}

	rloop := research.Report{}
	queryIter := qc.ExpandedQuery
	allDocs := make([]Document, 0, 64)
	errMap := map[string]string{}

	for iter := 1; iter <= pol.MaxIterations; iter++ {
		qc.ExpandedQuery = queryIter
		docs, errs := o.concurrentRetrieve(ctx, qc)
		allDocs = append(allDocs, docs...)
		for k, v := range errs {
			errMap[k] = v
		}

		dedup := dedupeDocs(allDocs)
		rankedIter, _ := o.ranker.Rank(queryIter, dedup)
		scores := extractScores(rankedIter)
		cont, hint := o.research.ShouldContinue(iter, pol.MaxIterations, scores)
		o.research.Record(ctx, &rloop, iter, queryIter, scores, !cont, hint)
		if !cont {
			break
		}
		queryIter = o.research.RefineQuery(queryIter, hint, iter)
	}

	report.Errors = errMap
	report.ResearchTrace = research.FormatReport(rloop)
	if len(allDocs) == 0 {
		return report, fmt.Errorf("no retrieval results")
	}

	allDocs = dedupeDocs(allDocs)
	ranked, breakdown := o.ranker.Rank(qc.ExpandedQuery, allDocs)
	report.Documents = ranked
	report.ScoreBreakdown = breakdown

	if o.cache != nil && pol.UseCache {
		_ = o.cache.Put(context.Background(), qc.ExpandedQuery, ranked, ttlByFreshness(qc.Freshness))
	}
	report.TimingsMS["total"] = time.Since(start).Milliseconds()
	return report, nil
}

func (o *SearchOrchestrator) concurrentRetrieve(ctx context.Context, qc qclass.QueryContext) ([]Document, map[string]string) {
	type result struct {
		source string
		docs   []Document
		err    error
	}
	ch := make(chan result, len(qc.Sources))
	var wg sync.WaitGroup

	for _, src := range qc.Sources {
		r, ok := o.retrievers[strings.ToLower(src)]
		if !ok {
			continue
		}
		wg.Add(1)
		go func(source string, retr Retriever) {
			defer wg.Done()
			var out []Document
			err := retry.Do(ctx, 2, 180*time.Millisecond, func() error {
				docs, err := retr.Search(ctx, qc.ExpandedQuery)
				if err != nil {
					return err
				}
				out = docs
				return nil
			})
			ch <- result{source: source, docs: out, err: err}
		}(src, r)
	}

	go func() {
		wg.Wait()
		close(ch)
	}()

	all := make([]Document, 0, 64)
	errors := map[string]string{}
	for res := range ch {
		if res.err != nil {
			errors[res.source] = res.err.Error()
			continue
		}
		all = append(all, res.docs...)
	}
	return all, errors
}

func dedupeDocs(in []Document) []Document {
	seen := map[string]struct{}{}
	out := make([]Document, 0, len(in))
	for _, d := range in {
		k := strings.TrimSpace(strings.ToLower(d.URL))
		if k == "" {
			k = strings.TrimSpace(strings.ToLower(d.Title))
		}
		if k == "" {
			continue
		}
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, d)
	}
	return out
}

func ttlByFreshness(f string) time.Duration {
	switch strings.ToLower(f) {
	case "high":
		return 8 * time.Minute
	default:
		return 45 * time.Minute
	}
}

func extractScores(docs []Document) []float64 {
	out := make([]float64, 0, len(docs))
	for _, d := range docs {
		out = append(out, d.Score)
	}
	return out
}
