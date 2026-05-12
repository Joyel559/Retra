package freshness

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"retrafull/internal/search"
)

type Signal struct {
	Timestamp          time.Time
	RecencyScore       float64
	Confidence         float64
	BreakingNewsWeight float64
	Method             string
}

type Extractor struct{}

func NewExtractor() *Extractor { return &Extractor{} }

var (
	reYYYYMMDD = regexp.MustCompile(`(20\d{2})[-_/](0[1-9]|1[0-2])[-_/]([0-2]\d|3[01])`)
	reYYYYMM   = regexp.MustCompile(`(20\d{2})[-_/](0[1-9]|1[0-2])`)
)

func (e *Extractor) Extract(doc search.Document, queryFreshness string) Signal {
	now := time.Now().UTC()
	if !doc.PublishedAt.IsZero() {
		return Signal{
			Timestamp:          doc.PublishedAt,
			RecencyScore:       recency(now, doc.PublishedAt),
			Confidence:         0.95,
			BreakingNewsWeight: breakingWeight(queryFreshness, now.Sub(doc.PublishedAt)),
			Method:             "published_at",
		}
	}

	candidates := []string{doc.URL, doc.Snippet, doc.Content, doc.Title}
	for _, text := range candidates {
		if ts, ok := parseDate(text); ok {
			return Signal{
				Timestamp:          ts,
				RecencyScore:       recency(now, ts),
				Confidence:         0.65,
				BreakingNewsWeight: breakingWeight(queryFreshness, now.Sub(ts)),
				Method:             "regex_date",
			}
		}
	}

	return Signal{
		Timestamp:          time.Time{},
		RecencyScore:       0.15,
		Confidence:         0.10,
		BreakingNewsWeight: 0,
		Method:             "none",
	}
}

func parseDate(text string) (time.Time, bool) {
	text = strings.TrimSpace(text)
	if m := reYYYYMMDD.FindStringSubmatch(text); len(m) == 4 {
		y, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		d, _ := strconv.Atoi(m[3])
		return time.Date(y, time.Month(mo), d, 0, 0, 0, 0, time.UTC), true
	}
	if m := reYYYYMM.FindStringSubmatch(text); len(m) == 3 {
		y, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		return time.Date(y, time.Month(mo), 1, 0, 0, 0, 0, time.UTC), true
	}
	return time.Time{}, false
}

func recency(now, published time.Time) float64 {
	h := now.Sub(published).Hours()
	switch {
	case h < 6:
		return 1.2
	case h < 24:
		return 1.0
	case h < 24*7:
		return 0.8
	case h < 24*30:
		return 0.55
	case h < 24*180:
		return 0.25
	default:
		return 0.1
	}
}

func breakingWeight(freshness string, age time.Duration) float64 {
	if strings.ToLower(freshness) != "high" {
		return 0
	}
	if age < 12*time.Hour {
		return 0.5
	}
	if age < 48*time.Hour {
		return 0.2
	}
	return 0
}
