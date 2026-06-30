package state

import (
	"path/filepath"
	"testing"
	"time"
)

func TestApprovalStoreResolveAndConsume(t *testing.T) {
	store := NewApprovalStore(filepath.Join(t.TempDir(), "approvals.json"))
	now := time.Date(2026, 6, 29, 12, 0, 0, 0, time.UTC)

	if err := store.Create(ApprovalRequest{
		ID:        "req-1",
		Status:    ApprovalPending,
		ExpiresAt: now.Add(time.Minute),
	}); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if err := store.Resolve("req-1", ApprovalApproved, "ou_user", "ok", now); err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	got, err := store.Consume("req-1", now.Add(time.Second))
	if err != nil {
		t.Fatalf("Consume() error = %v", err)
	}
	if got.Status != ApprovalApproved {
		t.Fatalf("consumed status = %q, want approved", got.Status)
	}
	if got.ActorOpenID != "ou_user" {
		t.Fatalf("ActorOpenID = %q, want ou_user", got.ActorOpenID)
	}
	if _, err := store.Consume("req-1", now.Add(2*time.Second)); err == nil {
		t.Fatal("second Consume() error = nil, want replay protection")
	}
}

func TestApprovalStoreRejectsExpiredResolve(t *testing.T) {
	store := NewApprovalStore(filepath.Join(t.TempDir(), "approvals.json"))
	now := time.Date(2026, 6, 29, 12, 0, 0, 0, time.UTC)

	if err := store.Create(ApprovalRequest{
		ID:        "req-1",
		Status:    ApprovalPending,
		ExpiresAt: now.Add(time.Minute),
	}); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if err := store.Resolve("req-1", ApprovalApproved, "ou_user", "late", now.Add(2*time.Minute)); err == nil {
		t.Fatal("Resolve() error = nil, want expired error")
	}
}

func TestApprovalStoreResolveChoiceRecordsInstruction(t *testing.T) {
	store := NewApprovalStore(filepath.Join(t.TempDir(), "approvals.json"))
	now := time.Date(2026, 6, 29, 12, 0, 0, 0, time.UTC)

	if err := store.Create(ApprovalRequest{
		ID:        "req-1",
		Status:    ApprovalPending,
		ExpiresAt: now.Add(time.Minute),
	}); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if err := store.ResolveChoice("req-1", ApprovalDenied, ApprovalChoiceInstruction, "ou_user", "new instruction", "请先解释再执行", now); err != nil {
		t.Fatalf("ResolveChoice() error = %v", err)
	}
	got, err := store.Consume("req-1", now.Add(time.Second))
	if err != nil {
		t.Fatalf("Consume() error = %v", err)
	}
	if got.Status != ApprovalDenied {
		t.Fatalf("consumed status = %q, want denied", got.Status)
	}
	if got.Choice != ApprovalChoiceInstruction {
		t.Fatalf("Choice = %q, want 3", got.Choice)
	}
	if got.Instruction != "请先解释再执行" {
		t.Fatalf("Instruction = %q, want submitted instruction", got.Instruction)
	}
}

func TestApprovalStoreRejectsChoiceStatusMismatch(t *testing.T) {
	store := NewApprovalStore(filepath.Join(t.TempDir(), "approvals.json"))
	now := time.Date(2026, 6, 29, 12, 0, 0, 0, time.UTC)

	if err := store.ResolveChoice("req-1", ApprovalApproved, ApprovalChoiceInstruction, "ou_user", "bad", "instruction", now); err == nil {
		t.Fatal("ResolveChoice() error = nil, want choice/status mismatch")
	}
	if err := store.ResolveChoice("req-1", ApprovalDenied, ApprovalChoiceApprove, "ou_user", "bad", "", now); err == nil {
		t.Fatal("ResolveChoice() error = nil, want choice/status mismatch")
	}
}
