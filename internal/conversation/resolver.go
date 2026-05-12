package conversation

import "strings"

type Resolution struct {
	IsFollowUp      bool
	FollowUpType    string
	ResolvedSubject string
	Notes           map[string]string
}

func Resolve(input string, state ConversationState) Resolution {
	raw := strings.TrimSpace(input)
	q := strings.ToLower(raw)
	res := Resolution{Notes: map[string]string{}}
	if raw == "" {
		return res
	}

	if isFollowUpQuery(q) {
		res.IsFollowUp = true
	}
	if hasPronounReference(q) && state.ActiveTopic != "" {
		res.IsFollowUp = true
		res.ResolvedSubject = state.ActiveTopic
	}

	if isWeatherUnitFollowUp(q) && (state.ActiveTopic == "weather" || state.CurrentContext["weather_location"] != "") {
		res.IsFollowUp = true
		res.FollowUpType = "weather_unit"
		res.ResolvedSubject = state.CurrentContext["weather_location"]
		if res.ResolvedSubject == "" {
			res.ResolvedSubject = "current location"
		}
		res.Notes["topic"] = "weather"
		res.Notes["reuse_last_tool"] = "true"
		return res
	}

	if strings.HasPrefix(q, "what about ") && state.ActiveTopic != "" {
		res.IsFollowUp = true
		res.FollowUpType = "topic_extension"
		res.ResolvedSubject = state.ActiveTopic
		res.Notes["topic"] = state.ActiveTopic
	}

	if strings.Contains(q, "compare with ") && len(state.ActiveEntities) > 0 {
		res.IsFollowUp = true
		res.FollowUpType = "comparison"
		res.ResolvedSubject = state.ActiveEntities[0]
		res.Notes["primary_entity"] = state.ActiveEntities[0]
	}

	return res
}

func isFollowUpQuery(q string) bool {
	markers := []string{
		"what about", "and", "also", "then", "compare", "it", "that", "this",
		"same", "now", "say in", "in celsius", "in fahrenheit", "how about",
	}
	if len(strings.Fields(q)) <= 6 {
		for _, m := range markers {
			if strings.Contains(q, m) {
				return true
			}
		}
	}
	for _, m := range []string{"what about", "compare with", "say in", "in celsius", "in fahrenheit"} {
		if strings.Contains(q, m) {
			return true
		}
	}
	return false
}

func hasPronounReference(q string) bool {
	for _, p := range []string{" it", " this", " that", " they", " them", " those", " these"} {
		if strings.Contains(" "+q, p) {
			return true
		}
	}
	return false
}

func isWeatherUnitFollowUp(q string) bool {
	if strings.Contains(q, "celsius") || strings.Contains(q, "fahrenheit") {
		return true
	}
	for _, s := range []string{"temp in c", "temp in f", "say temperature", "convert temperature"} {
		if strings.Contains(q, s) {
			return true
		}
	}
	return false
}
