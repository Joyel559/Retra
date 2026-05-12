package agent

import (
	"context"
	"strings"

	"retrafull/internal/core"
)

type DeterministicPlanner struct{}

func NewDeterministicPlanner() *DeterministicPlanner {
	return &DeterministicPlanner{}
}

func (p *DeterministicPlanner) BuildPlan(_ context.Context, req core.AgentRequest) (core.Plan, error) {
	q := strings.TrimSpace(strings.ToLower(req.Query()))
	plan := core.Plan{
		Goal:      "Answer user query with grounded context",
		Reasoning: "Deterministic planner chooses fixed steps for observability",
		Steps: []core.PlanStep{
			{Name: "memory_recall", Action: "Recall related session memory"},
			{Name: "retrieval", Action: "Collect multi-source evidence via retrieval orchestrator"},
			{Name: "respond", Action: "Generate final answer with citations"},
		},
		Tools: []string{"memory_recall", "retrieval_orchestrator"},
	}
	if shouldReuseSessionContext(req, q) {
		plan.Goal = "Answer follow-up from recent session context"
		plan.Reasoning = "Follow-up detected: reuse session memory and recent tool evidence; skip fresh retrieval"
		plan.Steps = []core.PlanStep{
			{Name: "memory_recall", Action: "Recall immediately relevant prior turn context"},
			{Name: "respond", Action: "Answer using conversational continuity"},
		}
		plan.Tools = []string{"memory_recall"}
		return plan, nil
	}

	if isWeatherQuery(q) {
		plan.Reasoning = "Weather query: fetch live weather signal first, then corroborate with web sources"
		plan.Steps = []core.PlanStep{
			{Name: "weather_now", Action: "Fetch current weather snapshot"},
			{Name: "retrieval", Action: "Collect supporting multi-source evidence"},
			{Name: "respond", Action: "Generate concise answer with fresh data"},
		}
		plan.Tools = []string{"weather_now", "retrieval_orchestrator"}
	}
	if isTimeSensitiveQuery(q) && !isWeatherQuery(q) {
		plan.Reasoning = "Time-sensitive query: prioritize fresh web evidence and avoid stale memory bias"
		plan.Steps = []core.PlanStep{
			{Name: "retrieval", Action: "Collect fresh multi-source evidence"},
			{Name: "respond", Action: "Generate answer using current sources"},
		}
		plan.Tools = []string{"retrieval_orchestrator"}
	}
	if strings.Contains(q, "summarize") || strings.Contains(q, "summary") {
		plan.Steps = append(plan.Steps, core.PlanStep{Name: "summarize", Action: "Summarize ranked documents"})
	}
	return plan, nil
}

func shouldReuseSessionContext(req core.AgentRequest, q string) bool {
	if !req.IsFollowUp {
		return false
	}
	if req.Context["reuse_last_tool"] == "true" {
		return true
	}
	if req.Context["topic"] == "weather" {
		if strings.Contains(q, "celsius") || strings.Contains(q, "fahrenheit") || strings.Contains(q, "say in") || strings.Contains(q, "convert") {
			return true
		}
	}
	return false
}

func isWeatherQuery(q string) bool {
	keywords := []string{"weather", "temperature", "rain", "forecast", "climate"}
	for _, k := range keywords {
		if strings.Contains(q, k) {
			return true
		}
	}
	return false
}

func isTimeSensitiveQuery(q string) bool {
	keywords := []string{
		"today", "now", "current", "latest", "live", "breaking", "recent", "new",
		"weather", "news", "events", "score", "price",
	}
	for _, k := range keywords {
		if strings.Contains(q, k) {
			return true
		}
	}
	return false
}
