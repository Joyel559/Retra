package context

import (
	"fmt"
	"sort"
	"strings"

	"retrafull/internal/core"
	"retrafull/internal/prompt"
)

type Builder struct {
	pm *prompt.Manager
}

func NewBuilder(pm *prompt.Manager) *Builder {
	return &Builder{pm: pm}
}

func (b *Builder) Build(req core.AgentRequest, plan core.Plan, toolCalls []core.ToolCall, memories []core.MemoryRecord) []core.Message {
	msgs := make([]core.Message, 0, 3+len(memories))
	msgs = append(msgs, core.Message{Role: core.RoleSystem, Content: b.pm.SystemPrompt()})

	if req.IsFollowUp || strings.TrimSpace(req.EffectiveInput) != "" || len(req.Context) > 0 {
		var sb strings.Builder
		sb.WriteString("Conversation context:\n")
		if req.IsFollowUp {
			sb.WriteString("- Follow-up detected: true\n")
		}
		if strings.TrimSpace(req.EffectiveInput) != "" && strings.TrimSpace(req.EffectiveInput) != strings.TrimSpace(req.UserInput) {
			fmt.Fprintf(&sb, "- Rewritten query: %s\n", strings.TrimSpace(req.EffectiveInput))
		}
		keys := make([]string, 0, len(req.Context))
		for k := range req.Context {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			v := req.Context[k]
			if strings.TrimSpace(v) == "" {
				continue
			}
			fmt.Fprintf(&sb, "- %s: %s\n", k, v)
		}
		msgs = append(msgs, core.Message{Role: core.RoleSystem, Content: sb.String()})
	}

	if len(memories) > 0 {
		var sb strings.Builder
		sb.WriteString("Relevant memory:\n")
		for i, m := range memories {
			fmt.Fprintf(&sb, "%d. (%s) %s\n", i+1, m.CreatedAt.Format("2006-01-02"), m.Content)
		}
		msgs = append(msgs, core.Message{Role: core.RoleSystem, Content: sb.String()})
	}

	if len(toolCalls) > 0 {
		var sb strings.Builder
		sb.WriteString("Tool outputs:\n")
		for _, c := range toolCalls {
			fmt.Fprintf(&sb, "[%s]\n%s\n", c.Tool, c.Output)
		}
		msgs = append(msgs, core.Message{Role: core.RoleSystem, Content: sb.String()})
	}

	msgs = append(msgs, core.Message{Role: core.RoleUser, Content: req.UserInput})
	_ = plan
	return msgs
}
