package loop

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"
)

// ErrRunnerStateAgentMismatch means runner.json belongs to a different lane.
var ErrRunnerStateAgentMismatch = errors.New("runner state agent_id mismatch")

const (
	AttentionAuto   = "auto"
	AttentionManual = "manual"
)

// RunnerState is local diagnostic/recovery state for `agentchute serve`.
// Registration last_seen remains the liveness source of truth.
//
// Pull-only (simple-again Gate 6c): the runner no longer owns a receive socket
// and a registration publishes no wake target, so there is no SocketPath field.
type RunnerState struct {
	Attention       string      `json:"attention"`
	AgentID         string      `json:"agent_id"`
	Host            string      `json:"host,omitempty"`
	RunnerPID       int         `json:"runner_pid"`
	ChildPID        int         `json:"child_pid,omitempty"`
	StartedAt       time.Time   `json:"started_at"`
	LastPoll        time.Time   `json:"last_poll,omitempty"`
	WaitingSince    time.Time   `json:"waiting_since,omitempty"`
	Held            *ReceiveSet `json:"held,omitempty"`
	HeldUnconfirmed bool        `json:"held_unconfirmed,omitempty"`
	LastInjection   time.Time   `json:"last_injection,omitempty"`
	PendingWake     bool        `json:"pending_wake"`
	Status          string      `json:"status"`
}

// SaveRunnerState writes runner state atomically under state/<agent>/.
func SaveRunnerState(cfg *Config, st RunnerState) error {
	if err := ValidateAgentID(st.AgentID); err != nil {
		return err
	}
	if st.Attention == "" {
		st.Attention = AttentionAuto
	}
	if st.StartedAt.IsZero() {
		st.StartedAt = time.Now().UTC()
	}
	st.StartedAt = st.StartedAt.UTC()
	if !st.LastPoll.IsZero() {
		st.LastPoll = st.LastPoll.UTC()
	}
	if !st.LastInjection.IsZero() {
		st.LastInjection = st.LastInjection.UTC()
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return atomicWriteFile(cfg.RunnerStatePath(st.AgentID), data)
}

// LoadRunnerState reads state/<agent>/runner.json. An agent-id mismatch returns
// the decoded state with ErrRunnerStateAgentMismatch so callers can identify
// the file's actual owner without parsing error text.
func LoadRunnerState(cfg *Config, agentID string) (*RunnerState, error) {
	if err := ValidateAgentID(agentID); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(cfg.RunnerStatePath(agentID))
	if err != nil {
		return nil, err
	}
	var st RunnerState
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, err
	}
	if st.Attention == "" { // runner.json written before --attention
		st.Attention = AttentionAuto
	}
	if st.AgentID != agentID {
		return &st, fmt.Errorf("runner state reports agent_id=%q, expected %q: %w", st.AgentID, agentID, ErrRunnerStateAgentMismatch)
	}
	return &st, nil
}
