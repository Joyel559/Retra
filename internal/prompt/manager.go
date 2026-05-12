package prompt

import "strings"

type Manager struct {
	system string
}

func NewManager() *Manager {
	return &Manager{system: strings.TrimSpace(`You are a local-first autonomous web search and reasoning agent.
Rules:
- Be precise and concise.
- Prefer evidence from retrieved tools.
- If evidence is weak, state uncertainty.
- Keep outputs deterministic and structured.
- Do not paste raw tool dumps.
- Response format must be:
  1. <answer point>
  2. <answer point>
  Summary: <short summary>
  Resources:
  1. <url>
  2. <url>
- Never place URLs inside answer points. URLs must appear only in the Resources section.`)}
}

func (m *Manager) SystemPrompt() string {
	return m.system
}
