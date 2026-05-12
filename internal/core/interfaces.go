package core

import "context"

type Planner interface {
	BuildPlan(ctx context.Context, req AgentRequest) (Plan, error)
}

type Tool interface {
	Name() string
	Execute(ctx context.Context, input map[string]string) (string, error)
}

type ToolEngine interface {
	Register(tool Tool)
	Execute(ctx context.Context, plan Plan, req AgentRequest) ([]ToolCall, error)
}

type MemoryStore interface {
	Store(ctx context.Context, rec MemoryRecord) error
	Recall(ctx context.Context, sessionID, query string, limit int) ([]MemoryRecord, error)
}

type ContextBuilder interface {
	Build(req AgentRequest, plan Plan, toolCalls []ToolCall, memories []MemoryRecord) []Message
}

type LLMClient interface {
	Complete(ctx context.Context, messages []Message) (string, error)
	Stream(ctx context.Context, messages []Message, onToken func(string)) error
}

type SearchEngine interface {
	Search(ctx context.Context, query string, limit int) ([]SearchResult, error)
}

type Ranker interface {
	Rank(query string, docs []SearchResult) []SearchResult
}

type Summarizer interface {
	Summarize(ctx context.Context, query string, docs []SearchResult) (string, error)
}
