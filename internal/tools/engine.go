package tools

import (
	"context"
	"fmt"
	"sync"
	"time"

	"retrafull/internal/core"
)

type Engine struct {
	mu    sync.RWMutex
	tools map[string]core.Tool
}

func NewEngine() *Engine {
	return &Engine{tools: map[string]core.Tool{}}
}

func (e *Engine) Register(tool core.Tool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.tools[tool.Name()] = tool
}

func (e *Engine) Execute(ctx context.Context, plan core.Plan, req core.AgentRequest) ([]core.ToolCall, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	results := make([]core.ToolCall, 0, len(plan.Tools))

	for _, name := range plan.Tools {
		tool, ok := e.tools[name]
		if !ok {
			results = append(results, core.ToolCall{Tool: name, Error: "tool not registered"})
			continue
		}
		start := time.Now()
		out, err := tool.Execute(ctx, map[string]string{
			"query":      req.Query(),
			"session_id": req.SessionID,
		})
		call := core.ToolCall{Tool: name, Output: out, Duration: time.Since(start)}
		if err != nil {
			call.Error = fmt.Sprintf("%v", err)
		}
		results = append(results, call)
	}
	return results, nil
}
