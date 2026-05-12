package conversation

import (
	"sync"
	"time"
)

type Manager struct {
	mu    sync.RWMutex
	state map[string]*ConversationState
	ttl   time.Duration
}

func NewManager(ttl time.Duration) *Manager {
	if ttl <= 0 {
		ttl = 30 * time.Minute
	}
	return &Manager{state: map[string]*ConversationState{}, ttl: ttl}
}

func (m *Manager) Get(sessionID string) ConversationState {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pruneLocked()

	st, ok := m.state[sessionID]
	if !ok {
		fresh := &ConversationState{
			SessionID:      sessionID,
			CurrentContext: map[string]string{},
			UpdatedAt:      time.Now().UTC(),
		}
		m.state[sessionID] = fresh
		return cloneState(*fresh)
	}
	if st.CurrentContext == nil {
		st.CurrentContext = map[string]string{}
	}
	st.UpdatedAt = time.Now().UTC()
	return cloneState(*st)
}

func (m *Manager) Update(sessionID string, fn func(*ConversationState)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pruneLocked()

	st, ok := m.state[sessionID]
	if !ok {
		st = &ConversationState{SessionID: sessionID, CurrentContext: map[string]string{}}
		m.state[sessionID] = st
	}
	if st.CurrentContext == nil {
		st.CurrentContext = map[string]string{}
	}
	fn(st)
	st.UpdatedAt = time.Now().UTC()
}

func (m *Manager) pruneLocked() {
	now := time.Now().UTC()
	for sid, st := range m.state {
		if now.Sub(st.UpdatedAt) > m.ttl {
			delete(m.state, sid)
		}
	}
}

func cloneState(in ConversationState) ConversationState {
	out := in
	out.ActiveEntities = append([]string(nil), in.ActiveEntities...)
	out.RecentQueries = append([]string(nil), in.RecentQueries...)
	out.UnresolvedItems = append([]string(nil), in.UnresolvedItems...)
	out.LastToolResults = append([]ToolResult(nil), in.LastToolResults...)
	out.CurrentContext = map[string]string{}
	for k, v := range in.CurrentContext {
		out.CurrentContext[k] = v
	}
	return out
}
