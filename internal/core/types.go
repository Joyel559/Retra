package core

import (
	"strings"
	"time"
)

type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

type Message struct {
	Role    Role
	Content string
}

type AgentRequest struct {
	UserInput      string
	SessionID      string
	EffectiveInput string
	IsFollowUp     bool
	Context        map[string]string
}

func (r AgentRequest) Query() string {
	if strings.TrimSpace(r.EffectiveInput) != "" {
		return strings.TrimSpace(r.EffectiveInput)
	}
	return strings.TrimSpace(r.UserInput)
}

type AgentResponse struct {
	Answer     string
	Plan       Plan
	ToolCalls  []ToolCall
	References []SearchResult
	DurationMS int64
}

type Plan struct {
	Goal      string
	Steps     []PlanStep
	Tools     []string
	Reasoning string
}

type PlanStep struct {
	Name   string
	Action string
}

type ToolCall struct {
	Tool     string
	Input    map[string]string
	Output   string
	Error    string
	Duration time.Duration
}

type SearchResult struct {
	Title       string
	URL         string
	Snippet     string
	Content     string
	Score       float64
	FetchedAt   time.Time
	SourceQuery string
}

type MemoryRecord struct {
	ID        int64
	SessionID string
	Role      string
	Content   string
	Keywords  string
	CreatedAt time.Time
	Score     float64
}
