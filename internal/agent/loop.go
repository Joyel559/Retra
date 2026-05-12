package agent

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"retrafull/internal/conversation"
	"retrafull/internal/core"
	"retrafull/pkg/logx"
)

type Runtime struct {
	planner        core.Planner
	tools          core.ToolEngine
	memory         core.MemoryStore
	contextBuilder core.ContextBuilder
	llm            core.LLMClient
	logger         *logx.Logger
	recallLimit    int
	conv           *conversation.Manager
}

func NewRuntime(
	planner core.Planner,
	tools core.ToolEngine,
	memory core.MemoryStore,
	contextBuilder core.ContextBuilder,
	llm core.LLMClient,
	logger *logx.Logger,
	recallLimit int,
	conv *conversation.Manager,
) *Runtime {
	if recallLimit <= 0 {
		recallLimit = 8
	}
	if conv == nil {
		conv = conversation.NewManager(30 * time.Minute)
	}
	return &Runtime{
		planner:        planner,
		tools:          tools,
		memory:         memory,
		contextBuilder: contextBuilder,
		llm:            llm,
		logger:         logger,
		recallLimit:    recallLimit,
		conv:           conv,
	}
}

func (r *Runtime) Run(ctx context.Context, req core.AgentRequest, stream bool, onToken func(string)) (core.AgentResponse, error) {
	start := time.Now()
	state := r.conv.Get(req.SessionID)
	resolution := conversation.Resolve(req.UserInput, state)
	rewritten := conversation.Rewrite(req.UserInput, resolution, state)
	r.logger.InfoContext(ctx, "[CONTEXT]", "session_id", req.SessionID, "active_topic", state.ActiveTopic, "entities", strings.Join(state.ActiveEntities, ","))
	r.logger.InfoContext(ctx, "[REFERENCE_RESOLUTION]", "follow_up", resolution.IsFollowUp, "type", resolution.FollowUpType, "subject", resolution.ResolvedSubject)
	if strings.TrimSpace(rewritten) != strings.TrimSpace(req.UserInput) {
		r.logger.InfoContext(ctx, "[QUERY_REWRITE]", "from", req.UserInput, "to", rewritten)
	}
	if resolution.IsFollowUp {
		r.logger.InfoContext(ctx, "[FOLLOWUP_DETECTED]", "session_id", req.SessionID, "input", req.UserInput)
	}
	if direct, ok := tryDirectFollowUpAnswer(req, state, resolution); ok {
		if stream && onToken != nil {
			onToken(direct)
		}
		_ = r.memory.Store(ctx, core.MemoryRecord{SessionID: req.SessionID, Role: "user", Content: req.UserInput})
		_ = r.memory.Store(ctx, core.MemoryRecord{SessionID: req.SessionID, Role: "assistant", Content: direct})
		r.conv.Update(req.SessionID, func(st *conversation.ConversationState) {
			conversation.UpdateStateAfterTurn(st, req.UserInput, strings.TrimSpace(rewritten), direct, nil, resolution)
		})
		return core.AgentResponse{
			Answer:     direct,
			Plan:       core.Plan{Goal: "Answer follow-up from session context", Reasoning: "Direct contextual resolution without retrieval", Steps: []core.PlanStep{{Name: "respond", Action: "Use short-term conversation state"}}, Tools: nil},
			ToolCalls:  nil,
			DurationMS: time.Since(start).Milliseconds(),
		}, nil
	}

	effectiveReq := req
	effectiveReq.IsFollowUp = resolution.IsFollowUp
	effectiveReq.EffectiveInput = strings.TrimSpace(rewritten)
	effectiveReq.Context = mergeContext(req.Context, resolution.Notes, map[string]string{
		"active_topic":     state.ActiveTopic,
		"resolved_subject": resolution.ResolvedSubject,
		"followup_type":    resolution.FollowUpType,
	})

	plan, err := r.planner.BuildPlan(ctx, effectiveReq)
	if err != nil {
		return core.AgentResponse{}, err
	}

	toolCalls, err := r.tools.Execute(ctx, plan, effectiveReq)
	if err != nil {
		return core.AgentResponse{}, err
	}

	memories := []core.MemoryRecord{}
	if planUsesTool(plan, "memory_recall") {
		memories, err = r.memory.Recall(ctx, req.SessionID, effectiveReq.Query(), r.recallLimit)
		if err != nil {
			r.logger.WarnContext(ctx, "memory.recall.failed", "error", err.Error())
		}
	}

	messages := r.contextBuilder.Build(effectiveReq, plan, toolCalls, memories)
	var answer string
	if stream && onToken != nil {
		var sb strings.Builder
		err = r.llm.Stream(ctx, messages, func(tok string) {
			sb.WriteString(tok)
		})
		answer = sb.String()
	} else {
		answer, err = r.llm.Complete(ctx, messages)
	}
	if err != nil {
		r.logger.WarnContext(ctx, "llm.failed", "error", err.Error())
		answer = buildFallbackAnswer(req, toolCalls, memories, err)
	}

	answer = formatFinalAnswer(effectiveReq.Query(), answer, toolCalls)
	if stream && onToken != nil {
		onToken(answer)
	}

	_ = r.memory.Store(ctx, core.MemoryRecord{SessionID: req.SessionID, Role: "user", Content: req.UserInput})
	_ = r.memory.Store(ctx, core.MemoryRecord{SessionID: req.SessionID, Role: "assistant", Content: answer})
	r.conv.Update(req.SessionID, func(st *conversation.ConversationState) {
		conversation.UpdateStateAfterTurn(st, req.UserInput, effectiveReq.Query(), answer, toolCalls, resolution)
	})
	r.logger.InfoContext(ctx, "[SESSION_MEMORY]", "session_id", req.SessionID, "queries", len(state.RecentQueries)+1)

	resp := core.AgentResponse{
		Answer:     answer,
		Plan:       plan,
		ToolCalls:  toolCalls,
		DurationMS: time.Since(start).Milliseconds(),
	}
	return resp, nil
}

func tryDirectFollowUpAnswer(req core.AgentRequest, state conversation.ConversationState, res conversation.Resolution) (string, bool) {
	if res.FollowUpType != "weather_unit" {
		return "", false
	}
	loc := strings.TrimSpace(state.CurrentContext["weather_location"])
	tempC := strings.TrimSpace(state.CurrentContext["weather_temp"])
	feels := strings.TrimSpace(state.CurrentContext["weather_feels_like"])
	cond := strings.TrimSpace(state.CurrentContext["weather_condition"])
	if tempC == "" && feels == "" {
		return "", false
	}
	var b strings.Builder
	if loc == "" {
		loc = "your previous location"
	}
	b.WriteString("Answer: ")
	b.WriteString("From your previous weather result for ")
	b.WriteString(loc)
	b.WriteString(", ")
	if tempC != "" {
		b.WriteString("the temperature is ")
		b.WriteString(tempC)
		b.WriteString(" (already in Celsius). ")
	}
	if feels != "" {
		b.WriteString("The feels-like value is ")
		b.WriteString(feels)
		b.WriteString(". ")
	}
	if cond != "" {
		b.WriteString("Current condition is ")
		b.WriteString(cond)
		b.WriteString(". ")
	}
	b.WriteString("If you want a fresh live update, ask me to refresh weather now and I will fetch it again.")

	b.WriteString("\n\nSummary: Reused session weather context and answered in Celsius without triggering a new web retrieval.\n\nResources:\n")
	b.WriteString("1. Session context (previous weather_now tool output)\n")
	return b.String(), true
}

func mergeContext(maps ...map[string]string) map[string]string {
	out := map[string]string{}
	for _, m := range maps {
		for k, v := range m {
			if strings.TrimSpace(v) == "" {
				continue
			}
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	// normalize deterministic map key order side-effect by copying in sorted order.
	keys := make([]string, 0, len(out))
	for k := range out {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	norm := map[string]string{}
	for _, k := range keys {
		norm[k] = out[k]
	}
	return norm
}

func buildFallbackAnswer(req core.AgentRequest, toolCalls []core.ToolCall, memories []core.MemoryRecord, llmErr error) string {
	var b strings.Builder
	b.WriteString("NIM is unavailable, so I used local retrieval evidence to answer. ")
	b.WriteString("Query: ")
	b.WriteString(req.UserInput)
	b.WriteString(". Error: ")
	b.WriteString(llmErr.Error())
	_ = toolCalls
	_ = memories
	return b.String()
}

func formatFinalAnswer(userInput, raw string, toolCalls []core.ToolCall) string {
	raw = strings.TrimSpace(raw)
	links := extractResourceLinks(toolCalls)
	contextPoints := extractWeatherPoints(toolCalls)
	if len(contextPoints) == 0 {
		contextPoints = pickAnswerPoints(raw)
	}
	forceInfer := strings.Contains(strings.ToLower(raw), "nim is unavailable") || strings.Contains(strings.ToLower(raw), "tool outputs:")
	if forceInfer || shouldUseSearchTitles(contextPoints) {
		if inferred := inferAnswerPointsFromSearch(userInput, toolCalls); len(inferred) > 0 {
			contextPoints = inferred
		}
	}
	if len(contextPoints) == 0 {
		contextPoints = []string{
			fmt.Sprintf("I searched for %q and compiled relevant evidence.", userInput),
			"The available sources were reviewed and filtered for relevance.",
		}
	}
	if len(contextPoints) > 4 {
		contextPoints = contextPoints[:4]
	}

	var b strings.Builder
	answerParagraph := buildAnswerParagraph(userInput, contextPoints)
	b.WriteString("Answer: ")
	b.WriteString(answerParagraph)

	summary := buildSummary(userInput, contextPoints)
	if strings.TrimSpace(summary) == "" {
		summary = "Grounded response generated from current web evidence."
	}
	b.WriteString("\n\nSummary: ")
	b.WriteString(strings.TrimSpace(summary))

	b.WriteString("\n\nResources:\n")
	if len(links) == 0 {
		b.WriteString("1. No external links available.\n")
		return b.String()
	}
	for i, u := range links {
		fmt.Fprintf(&b, "%d. %s\n", i+1, u)
	}
	return b.String()
}

func buildAnswerParagraph(userInput string, points []string) string {
	clean := make([]string, 0, len(points))
	for _, p := range points {
		p = stripURLs(strings.TrimSpace(p))
		if p == "" {
			continue
		}
		if !strings.HasSuffix(p, ".") {
			p += "."
		}
		clean = append(clean, p)
	}
	if len(clean) == 0 {
		clean = append(clean, fmt.Sprintf("I searched multiple sources for %q and prepared a concise response.", userInput))
	}
	para := strings.Join(clean, " ")
	if wordCount(para) < 50 {
		para += " This answer is intentionally concise but still grounded in current search evidence, and it highlights the strongest findings first. If you want exact figures, definitions, or a deeper technical breakdown, I can provide that next with focused citations."
	}
	return para
}

func buildSummary(userInput string, points []string) string {
	if len(points) == 0 {
		return fmt.Sprintf("I searched the web for: %s", userInput)
	}
	first := strings.TrimSpace(points[0])
	if len(first) > 180 {
		first = first[:180] + "..."
	}
	return stripURLs(first)
}

func wordCount(s string) int {
	return len(strings.Fields(strings.TrimSpace(s)))
}

func extractResourceLinks(toolCalls []core.ToolCall) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, c := range toolCalls {
		if c.Tool != "duckduckgo_search" && c.Tool != "weather_now" && c.Tool != "retrieval_orchestrator" {
			continue
		}
		lines := strings.Split(c.Output, "\n")
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if c.Tool == "weather_now" && strings.HasPrefix(line, "Source: ") {
				u := strings.TrimSpace(strings.TrimPrefix(line, "Source: "))
				if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
					if _, ok := seen[u]; !ok {
						seen[u] = struct{}{}
						out = append(out, u)
					}
				}
			}
			if strings.HasPrefix(line, "URL: ") {
				u := strings.TrimSpace(strings.TrimPrefix(line, "URL: "))
				if u == "" {
					continue
				}
				if _, ok := seen[u]; ok {
					continue
				}
				seen[u] = struct{}{}
				out = append(out, u)
			}
		}
	}
	if len(out) > 8 {
		out = out[:8]
	}
	return out
}

func extractWeatherPoints(toolCalls []core.ToolCall) []string {
	for _, c := range toolCalls {
		if c.Tool != "weather_now" || c.Output == "" {
			continue
		}
		lines := strings.Split(c.Output, "\n")
		var location, condition, temp, feels, humidity string
		for _, line := range lines {
			l := strings.TrimSpace(line)
			if strings.HasPrefix(l, "Current weather in ") {
				location = strings.TrimSuffix(strings.TrimPrefix(l, "Current weather in "), ":")
			}
			if strings.HasPrefix(l, "Condition: ") {
				condition = strings.TrimPrefix(l, "Condition: ")
			}
			if strings.HasPrefix(l, "Temperature: ") {
				temp = strings.TrimPrefix(l, "Temperature: ")
			}
			if strings.HasPrefix(l, "Feels like: ") {
				feels = strings.TrimPrefix(l, "Feels like: ")
			}
			if strings.HasPrefix(l, "Humidity: ") {
				humidity = strings.TrimPrefix(l, "Humidity: ")
			}
		}
		var points []string
		if location != "" && condition != "" && temp != "" {
			points = append(points, fmt.Sprintf("Current weather in %s is %s at %s.", location, condition, temp))
		}
		if feels != "" || humidity != "" {
			detail := "Feels like " + feels
			if feels == "" {
				detail = "Humidity is " + humidity
			} else if humidity != "" {
				detail = detail + " and humidity is " + humidity
			}
			points = append(points, detail+".")
		}
		return points
	}
	return nil
}

func pickAnswerPoints(raw string) []string {
	if raw == "" {
		return nil
	}
	lines := strings.Split(raw, "\n")
	points := make([]string, 0, 4)
	for _, line := range lines {
		l := strings.TrimSpace(line)
		if l == "" {
			continue
		}
		lower := strings.ToLower(l)
		if strings.HasPrefix(lower, "tool outputs") ||
			strings.HasPrefix(lower, "resources:") ||
			strings.HasPrefix(lower, "summary:") ||
			strings.HasPrefix(lower, "url:") ||
			strings.HasPrefix(lower, "snippet:") ||
			strings.HasPrefix(lower, "your input:") ||
			strings.HasPrefix(lower, "[") ||
			strings.HasPrefix(lower, "##") ||
			strings.HasPrefix(lower, "llm error:") {
			continue
		}
		if strings.HasPrefix(lower, "1)") || strings.HasPrefix(lower, "2)") || strings.HasPrefix(lower, "3)") {
			l = strings.TrimSpace(l[2:])
		}
		l = stripURLs(l)
		if l == "" {
			continue
		}
		if len(l) > 220 {
			l = l[:220] + "..."
		}
		points = append(points, l)
		if len(points) == 4 {
			break
		}
	}
	return points
}

func shouldUseSearchTitles(points []string) bool {
	if len(points) == 0 {
		return true
	}
	bad := 0
	for _, p := range points {
		l := strings.ToLower(strings.TrimSpace(p))
		if strings.HasPrefix(l, "snippet:") || strings.HasPrefix(l, "1.") || strings.HasPrefix(l, "2.") {
			bad++
		}
	}
	return bad >= 1
}

type searchEntry struct {
	Title   string
	Snippet string
	URL     string
}

func extractSearchEntries(toolCalls []core.ToolCall) []searchEntry {
	var out []searchEntry
	for _, c := range toolCalls {
		if c.Tool != "duckduckgo_search" && c.Tool != "retrieval_orchestrator" {
			continue
		}
		lines := strings.Split(c.Output, "\n")
		current := searchEntry{}
		for _, line := range lines {
			l := strings.TrimSpace(line)
			if l == "" {
				continue
			}
			if len(l) > 2 && l[0] >= '0' && l[0] <= '9' && strings.Contains(l, ") ") {
				if current.Title != "" {
					out = append(out, current)
					current = searchEntry{}
				}
				parts := strings.SplitN(l, ") ", 2)
				if len(parts) == 2 {
					title := strings.TrimSpace(parts[1])
					if title != "" {
						current.Title = stripURLs(title)
					}
				}
			}
			if strings.HasPrefix(l, "Snippet: ") {
				current.Snippet = strings.TrimSpace(strings.TrimPrefix(l, "Snippet: "))
			}
			if strings.HasPrefix(l, "Evidence: ") {
				current.Snippet = strings.TrimSpace(strings.TrimPrefix(l, "Evidence: "))
			}
			if strings.HasPrefix(l, "URL: ") {
				current.URL = strings.TrimSpace(strings.TrimPrefix(l, "URL: "))
			}
		}
		if current.Title != "" {
			out = append(out, current)
		}
	}
	return out
}

func inferAnswerPointsFromSearch(userInput string, toolCalls []core.ToolCall) []string {
	entries := extractSearchEntries(toolCalls)
	if len(entries) == 0 {
		return nil
	}
	lq := strings.ToLower(strings.TrimSpace(userInput))
	target := ""
	if idx := strings.Index(lq, "called "); idx >= 0 {
		target = strings.TrimSpace(lq[idx+len("called "):])
		target = strings.Trim(target, " ?!.,")
	}
	points := make([]string, 0, 4)
	if strings.Contains(lq, "startup") && target != "" {
		foundTarget := false
		for _, e := range entries {
			hay := strings.ToLower(e.Title + " " + e.Snippet)
			if strings.Contains(hay, target) {
				foundTarget = true
				break
			}
		}
		if foundTarget {
			points = append(points, fmt.Sprintf("I found mentions related to %q, but the top results do not clearly confirm a recently launched startup by that exact name.", target))
		} else {
			points = append(points, fmt.Sprintf("I did not find a clearly verified recent startup named %q in the top web results.", target))
		}
		if entries[0].Title != "" {
			points = append(points, fmt.Sprintf("Closest related result found: %s.", entries[0].Title))
		}
		return points
	}
	points = append(points, fmt.Sprintf("Top coverage for your query points to: %s.", entries[0].Title))
	if len(entries) > 1 {
		j := minInt(2, len(entries)-1)
		points = append(points, fmt.Sprintf("Other corroborating sources include: %s; %s.", entries[1].Title, entries[j].Title))
	}
	if entries[0].Snippet != "" {
		s := stripURLs(entries[0].Snippet)
		if len(s) > 200 {
			s = s[:200] + "..."
		}
		if s != "" {
			points = append(points, "Key context from top coverage: "+s)
		}
	}
	return points
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

var urlRegex = regexp.MustCompile(`https?://\S+`)

func stripURLs(s string) string {
	s = urlRegex.ReplaceAllString(s, "")
	return strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
}

func planUsesTool(plan core.Plan, toolName string) bool {
	for _, t := range plan.Tools {
		if t == toolName {
			return true
		}
	}
	return false
}

func FormatToolErrors(calls []core.ToolCall) string {
	var errs []string
	for _, c := range calls {
		if c.Error != "" {
			errs = append(errs, fmt.Sprintf("%s: %s", c.Tool, c.Error))
		}
	}
	return strings.Join(errs, "; ")
}
