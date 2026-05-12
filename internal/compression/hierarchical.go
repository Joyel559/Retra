package compression

import (
	"sort"
	"strings"

	"retrafull/internal/search"
)

type TopicCluster struct {
	Topic    string
	Blocks   []Block
	Summary  string
	AvgScore float64
}

type HierarchicalResult struct {
	Clusters []TopicCluster
}

func BuildHierarchical(docs []search.Document, maxClusters int) HierarchicalResult {
	if maxClusters <= 0 {
		maxClusters = 4
	}
	bucket := map[string][]search.Document{}
	for _, d := range docs {
		topic := detectTopic(d)
		bucket[topic] = append(bucket[topic], d)
	}
	clusters := make([]TopicCluster, 0, len(bucket))
	for topic, arr := range bucket {
		res := NewCompressor(4).Compress(topic, arr)
		avg := 0.0
		for _, b := range res.Blocks {
			avg += b.Score
		}
		if len(res.Blocks) > 0 {
			avg /= float64(len(res.Blocks))
		}
		clusters = append(clusters, TopicCluster{
			Topic:    topic,
			Blocks:   res.Blocks,
			Summary:  res.Summary,
			AvgScore: avg,
		})
	}
	sort.SliceStable(clusters, func(i, j int) bool { return clusters[i].AvgScore > clusters[j].AvgScore })
	if len(clusters) > maxClusters {
		clusters = clusters[:maxClusters]
	}
	return HierarchicalResult{Clusters: clusters}
}

func detectTopic(d search.Document) string {
	s := strings.ToLower(d.Title + " " + d.Snippet)
	switch {
	case strings.Contains(s, "benchmark"):
		return "benchmark"
	case strings.Contains(s, "release") || strings.Contains(s, "launch"):
		return "release"
	case strings.Contains(s, "policy") || strings.Contains(s, "election") || strings.Contains(s, "politic"):
		return "politics"
	case strings.Contains(s, "latency") || strings.Contains(s, "performance"):
		return "performance"
	default:
		return "general"
	}
}
