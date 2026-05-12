package conversation

import "strings"

func Rewrite(input string, res Resolution, state ConversationState) string {
	raw := strings.TrimSpace(input)
	if raw == "" {
		return raw
	}
	if !res.IsFollowUp {
		return raw
	}

	q := strings.ToLower(raw)
	if res.FollowUpType == "weather_unit" {
		loc := state.CurrentContext["weather_location"]
		if loc == "" {
			loc = "the previous location"
		}
		if strings.Contains(q, "fahrenheit") || strings.Contains(q, " in f") {
			return "What is the current weather temperature in " + loc + " in Fahrenheit?"
		}
		return "What is the current weather temperature in " + loc + " in Celsius?"
	}

	if res.FollowUpType == "comparison" {
		target := extractAfter(raw, "compare with")
		primary := res.Notes["primary_entity"]
		if primary != "" && target != "" {
			return "Compare " + primary + " with " + target
		}
	}

	if strings.HasPrefix(strings.ToLower(raw), "what about ") && res.Notes["topic"] != "" {
		tail := strings.TrimSpace(raw[len("what about "):])
		if tail != "" {
			return "In the context of " + res.Notes["topic"] + ", what about " + tail + "?"
		}
	}

	if res.ResolvedSubject != "" && hasPronounReference(strings.ToLower(raw)) {
		return "Regarding " + res.ResolvedSubject + ": " + raw
	}
	return raw
}

func extractAfter(raw, marker string) string {
	idx := strings.Index(strings.ToLower(raw), marker)
	if idx < 0 {
		return ""
	}
	out := strings.TrimSpace(raw[idx+len(marker):])
	out = strings.Trim(out, " ?!.,")
	return out
}
