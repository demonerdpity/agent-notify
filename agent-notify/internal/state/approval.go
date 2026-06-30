package state

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type ApprovalStatus string
type ApprovalChoice string

const (
	ApprovalPending  ApprovalStatus = "pending"
	ApprovalApproved ApprovalStatus = "approved"
	ApprovalDenied   ApprovalStatus = "denied"
	ApprovalExpired  ApprovalStatus = "expired"
	ApprovalConsumed ApprovalStatus = "consumed"
)

const (
	ApprovalChoiceApprove     ApprovalChoice = "1"
	ApprovalChoiceDeny        ApprovalChoice = "2"
	ApprovalChoiceInstruction ApprovalChoice = "3"
)

type ApprovalRequest struct {
	ID             string         `json:"id"`
	Agent          string         `json:"agent"`
	Event          string         `json:"event"`
	SessionID      string         `json:"session_id"`
	TurnID         string         `json:"turn_id"`
	Workspace      string         `json:"workspace"`
	ToolName       string         `json:"tool_name"`
	ActorOpenID    string         `json:"actor_open_id,omitempty"`
	Status         ApprovalStatus `json:"status"`
	Choice         ApprovalChoice `json:"choice,omitempty"`
	Reason         string         `json:"reason,omitempty"`
	Instruction    string         `json:"instruction,omitempty"`
	CreatedAt      time.Time      `json:"created_at"`
	ExpiresAt      time.Time      `json:"expires_at"`
	ResolvedAt     time.Time      `json:"resolved_at,omitempty"`
	ConsumedAt     time.Time      `json:"consumed_at,omitempty"`
}

type ApprovalStore struct {
	path string
	mu   sync.Mutex
}

type approvalFileState struct {
	Requests map[string]ApprovalRequest `json:"requests"`
}

func NewApprovalStore(path string) *ApprovalStore {
	return &ApprovalStore{path: path}
}

func (s *ApprovalStore) Create(req ApprovalRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if req.ID == "" {
		return errors.New("approval id is empty")
	}
	if req.Status == "" {
		req.Status = ApprovalPending
	}
	st, err := s.load()
	if err != nil {
		return err
	}
	if existing, ok := st.Requests[req.ID]; ok && existing.Status == ApprovalPending {
		return fmt.Errorf("approval request already exists: %s", req.ID)
	}
	st.Requests[req.ID] = req
	return s.save(st)
}

func (s *ApprovalStore) Resolve(id string, status ApprovalStatus, actorOpenID, reason string, now time.Time) error {
	choice := ApprovalChoiceDeny
	if status == ApprovalApproved {
		choice = ApprovalChoiceApprove
	}
	return s.ResolveChoice(id, status, choice, actorOpenID, reason, "", now)
}

func (s *ApprovalStore) ResolveChoice(id string, status ApprovalStatus, choice ApprovalChoice, actorOpenID, reason, instruction string, now time.Time) error {
	if status != ApprovalApproved && status != ApprovalDenied {
		return fmt.Errorf("unsupported approval status: %s", status)
	}
	if choice != ApprovalChoiceApprove && choice != ApprovalChoiceDeny && choice != ApprovalChoiceInstruction {
		return fmt.Errorf("unsupported approval choice: %s", choice)
	}
	if choice == ApprovalChoiceApprove && status != ApprovalApproved {
		return fmt.Errorf("approve choice requires approved status")
	}
	if (choice == ApprovalChoiceDeny || choice == ApprovalChoiceInstruction) && status != ApprovalDenied {
		return fmt.Errorf("deny or instruction choice requires denied status")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	st, err := s.load()
	if err != nil {
		return err
	}
	req, ok := st.Requests[id]
	if !ok {
		return fmt.Errorf("approval request not found: %s", id)
	}
	if req.Status != ApprovalPending {
		return fmt.Errorf("approval request %s is not pending: %s", id, req.Status)
	}
	if !req.ExpiresAt.IsZero() && now.After(req.ExpiresAt) {
		req.Status = ApprovalExpired
		st.Requests[id] = req
		_ = s.save(st)
		return fmt.Errorf("approval request expired: %s", id)
	}
	req.Status = status
	req.Choice = choice
	req.ActorOpenID = actorOpenID
	req.Reason = reason
	req.Instruction = instruction
	req.ResolvedAt = now
	st.Requests[id] = req
	return s.save(st)
}

func (s *ApprovalStore) Consume(id string, now time.Time) (ApprovalRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	st, err := s.load()
	if err != nil {
		return ApprovalRequest{}, err
	}
	req, ok := st.Requests[id]
	if !ok {
		return ApprovalRequest{}, fmt.Errorf("approval request not found: %s", id)
	}
	if req.Status != ApprovalApproved && req.Status != ApprovalDenied {
		return ApprovalRequest{}, fmt.Errorf("approval request %s is not resolved: %s", id, req.Status)
	}
	req.ConsumedAt = now
	consumed := req
	req.Status = ApprovalConsumed
	st.Requests[id] = req
	if err := s.save(st); err != nil {
		return ApprovalRequest{}, err
	}
	return consumed, nil
}

func (s *ApprovalStore) Wait(ctx context.Context, id string, pollInterval time.Duration) (ApprovalRequest, error) {
	if pollInterval <= 0 {
		pollInterval = 500 * time.Millisecond
	}
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		req, err := s.get(id)
		if err == nil && (req.Status == ApprovalApproved || req.Status == ApprovalDenied) {
			return s.Consume(id, time.Now())
		}
		if err == nil && req.Status == ApprovalExpired {
			return ApprovalRequest{}, fmt.Errorf("approval request expired: %s", id)
		}
		select {
		case <-ctx.Done():
			return ApprovalRequest{}, ctx.Err()
		case <-ticker.C:
		}
	}
}

func (s *ApprovalStore) get(id string) (ApprovalRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	st, err := s.load()
	if err != nil {
		return ApprovalRequest{}, err
	}
	req, ok := st.Requests[id]
	if !ok {
		return ApprovalRequest{}, fmt.Errorf("approval request not found: %s", id)
	}
	if req.Status == ApprovalPending && !req.ExpiresAt.IsZero() && time.Now().After(req.ExpiresAt) {
		req.Status = ApprovalExpired
		st.Requests[id] = req
		_ = s.save(st)
	}
	return req, nil
}

func (s *ApprovalStore) load() (approvalFileState, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return approvalFileState{Requests: map[string]ApprovalRequest{}}, nil
	}
	if err != nil {
		return approvalFileState{}, err
	}

	var st approvalFileState
	if err := json.Unmarshal(data, &st); err != nil {
		return approvalFileState{}, err
	}
	if st.Requests == nil {
		st.Requests = map[string]ApprovalRequest{}
	}
	return st, nil
}

func (s *ApprovalStore) save(st approvalFileState) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, data, 0o644)
}
