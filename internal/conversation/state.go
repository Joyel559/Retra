package conversation

import "time"

type ToolResult struct {
	Tool      string
	Output    string
	Error     string
	Timestamp time.Time
}

type ConversationState struct {
	SessionID       string
	ActiveTopic     string
	ActiveEntities  []string
	ActiveIntent    string
	RecentQueries   []string
	LastToolResults []ToolResult
	CurrentContext  map[string]string
	UnresolvedItems []string
	LastResponse    string
	UpdatedAt       time.Time
}
