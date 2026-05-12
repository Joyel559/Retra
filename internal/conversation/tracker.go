package conversation

import (
	"regexp"
	"strings"
	"time"

	"retrafull/internal/core"
)

var entityRE = regexp.MustCompile(`\b([A-Z][a-zA-Z0-9\-]{2,}|[A-Z]{2,}[a-zA-Z0-9\-]*)\b`)

func UpdateStateAfterTurn(st *ConversationState, userInput, effectiveQuery, answer string, toolCalls []core.ToolCall, resolution Resolution) {
	now := time.Now().UTC()
	if st.CurrentContext == nil {
		st.CurrentContext = map[string]string{}
	}

	q := strings.TrimSpace(userInput)
	if q != "" {
		st.RecentQueries = appendBounded(st.RecentQueries, q, 8)
	}
	st.LastResponse = truncate(answer, 1000)

	topic := detectTopic(effectiveQuery)
	if topic != "" {
		st.ActiveTopic = topic
	}
	if resolution.Notes["topic"] != "" {
		st.ActiveTopic = resolution.Notes["topic"]
	}

	entities := mergeUnique(st.ActiveEntities, extractEntities(userInput))
	entities = mergeUnique(entities, extractEntities(effectiveQuery))
	st.ActiveEntities = limitSlice(entities, 8)

	st.LastToolResults = st.LastToolResults[:0]
	for _, tc := range toolCalls {
		st.LastToolResults = append(st.LastToolResults, ToolResult{
			Tool:      tc.Tool,
			Output:    truncate(tc.Output, 1200),
			Error:     tc.Error,
			Timestamp: now,
		})
		if tc.Tool == "weather_now" {
			extractWeatherContext(st.CurrentContext, tc.Output)
		}
	}
	if len(st.LastToolResults) > 6 {
		st.LastToolResults = st.LastToolResults[:6]
	}

	if len(st.UnresolvedItems) > 6 {
		st.UnresolvedItems = st.UnresolvedItems[:6]
	}
	st.UpdatedAt = now
}

func detectTopic(query string) string {
	q := strings.ToLower(query)
	switch {
	case strings.Contains(q, "weather") || strings.Contains(q, "temperature") || strings.Contains(q, "forecast"):
		return "weather"
	case strings.Contains(q, "news") || strings.Contains(q, "politics") || strings.Contains(q, "live") || strings.Contains(q, "today"):
		return "news"
	case strings.Contains(q, "code") || strings.Contains(q, "golang") || strings.Contains(q, "debug") || strings.Contains(q, "api"):
		return "coding"
	case strings.Contains(q, "compare"):
		return "comparison"
	default:
		return "general"
	}
}

func extractEntities(text string) []string {
	matches := entityRE.FindAllString(text, -1)
	if len(matches) == 0 {
		return nil
	}
	stop := map[string]struct{}{"What": {}, "How": {}, "Can": {}, "Now": {}, "Today": {}, "Current": {}, "Weather": {}}
	out := make([]string, 0, len(matches))
	seen := map[string]struct{}{}
	for _, m := range matches {
		if _, bad := stop[m]; bad {
			continue
		}
		if _, ok := seen[m]; ok {
			continue
		}
		seen[m] = struct{}{}
		out = append(out, m)
	}
	return out
}

func extractWeatherContext(ctx map[string]string, output string) {
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		l := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(l, "Current weather in "):
			loc := strings.TrimSuffix(strings.TrimPrefix(l, "Current weather in "), ":")
			loc = strings.TrimSpace(loc)
			if loc != "" {
				ctx["weather_location"] = loc
			}
		case strings.HasPrefix(l, "Temperature: "):
			ctx["weather_temp"] = strings.TrimSpace(strings.TrimPrefix(l, "Temperature: "))
		case strings.HasPrefix(l, "Feels like: "):
			ctx["weather_feels_like"] = strings.TrimSpace(strings.TrimPrefix(l, "Feels like: "))
		case strings.HasPrefix(l, "Condition: "):
			ctx["weather_condition"] = strings.TrimSpace(strings.TrimPrefix(l, "Condition: "))
		}
	}
}

func appendBounded(in []string, v string, max int) []string {
	in = append(in, v)
	if len(in) <= max {
		return in
	}
	return append([]string(nil), in[len(in)-max:]...)
}

func mergeUnique(base, add []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(base)+len(add))
	for _, s := range base {
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	for _, s := range add {
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

func limitSlice(in []string, max int) []string {
	if len(in) <= max {
		return in
	}
	return in[:max]
}

func truncate(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
