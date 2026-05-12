package semantic

import (
	"hash/fnv"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"

	"retrafull/internal/search"
)

type Reranker struct {
	dim   int
	cache map[string][]float64
	mu    sync.RWMutex
}

func NewReranker(dim int) *Reranker {
	if dim <= 0 {
		dim = 96
	}
	return &Reranker{dim: dim, cache: map[string][]float64{}}
}

func (r *Reranker) Similarity(query, text string) float64 {
	qv := r.embed("q|" + query)
	tv := r.embed("d|" + text)
	return cosine(qv, tv)
}

func (r *Reranker) RerankTopK(query string, docs []search.Document, k int) []search.Document {
	if len(docs) == 0 {
		return docs
	}
	if k <= 0 || k > len(docs) {
		k = len(docs)
	}
	head := append([]search.Document(nil), docs[:k]...)
	tail := append([]search.Document(nil), docs[k:]...)

	for i := range head {
		text := head[i].Title + " " + head[i].Snippet + " " + head[i].Content
		sim := r.Similarity(query, text)
		head[i].Score += sim * 0.9
		if head[i].Metadata == nil {
			head[i].Metadata = map[string]string{}
		}
		head[i].Metadata["semantic_similarity"] = strconv.FormatFloat(sim, 'f', 4, 64)
	}

	sort.SliceStable(head, func(i, j int) bool {
		if head[i].Score == head[j].Score {
			return head[i].URL < head[j].URL
		}
		return head[i].Score > head[j].Score
	})

	return append(head, tail...)
}

func (r *Reranker) embed(text string) []float64 {
	key := strings.ToLower(strings.TrimSpace(text))
	r.mu.RLock()
	if v, ok := r.cache[key]; ok {
		r.mu.RUnlock()
		return v
	}
	r.mu.RUnlock()

	vec := make([]float64, r.dim)
	for _, tok := range strings.Fields(key) {
		h := fnv.New64a()
		_, _ = h.Write([]byte(tok))
		x := h.Sum64()
		idx := int(x % uint64(r.dim))
		sign := 1.0
		if x%2 == 0 {
			sign = -1.0
		}
		vec[idx] += sign
	}
	normalize(vec)

	r.mu.Lock()
	r.cache[key] = vec
	r.mu.Unlock()
	return vec
}

func cosine(a, b []float64) float64 {
	dot, na, nb := 0.0, 0.0, 0.0
	for i := 0; i < len(a) && i < len(b); i++ {
		dot += a[i] * b[i]
		na += a[i] * a[i]
		nb += b[i] * b[i]
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

func normalize(v []float64) {
	n := 0.0
	for _, x := range v {
		n += x * x
	}
	if n == 0 {
		return
	}
	n = math.Sqrt(n)
	for i := range v {
		v[i] /= n
	}
}
