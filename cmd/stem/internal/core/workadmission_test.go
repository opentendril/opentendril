package core

import (
	"context"
	"errors"
	"testing"
)

func TestWorkAdmissionCloseRefusesActiveAndRestoresAdmission(t *testing.T) {
	gate := NewWorkAdmission()
	lease, err := gate.admit()
	if err != nil {
		t.Fatalf("admit work: %v", err)
	}
	if active, err := gate.CloseForUpgrade("upgrade-a"); active != 1 || !errors.Is(err, ErrWorkInProgress) {
		t.Fatalf("CloseForUpgrade() = (%d, %v), want (1, ErrWorkInProgress)", active, err)
	}
	if got := gate.Snapshot(); got.State != "open" || got.ActiveWork != 1 {
		t.Fatalf("snapshot after busy refusal = %+v, want open with one active item", got)
	}
	lease.release()
	if active, err := gate.CloseForUpgrade("upgrade-a"); active != 0 || err != nil {
		t.Fatalf("CloseForUpgrade() after settlement = (%d, %v), want (0, nil)", active, err)
	}
	if _, err := gate.admit(); !errors.Is(err, ErrWorkAdmissionClosed) {
		t.Fatalf("admission after successful close = %v, want ErrWorkAdmissionClosed", err)
	}
	if err := gate.Resume("upgrade-a"); err != nil {
		t.Fatalf("Resume() for gate owner: %v", err)
	}
	resumedLease, err := gate.admit()
	if err != nil {
		t.Fatalf("admission after Resume: %v", err)
	}
	resumedLease.release()
}

func TestWorkAdmissionLeaseRetainsDetachedWorkAcrossDispatchReturn(t *testing.T) {
	gate := NewWorkAdmission()
	lease, err := gate.admit()
	if err != nil {
		t.Fatalf("admit work: %v", err)
	}
	lease.retain()
	lease.release() // request returned; detached execution still owns a ref
	if got := gate.Snapshot(); got.State != "open" || got.ActiveWork != 1 {
		t.Fatalf("snapshot after dispatch return = %+v, want one active work lease", got)
	}
	if active, err := gate.CloseForUpgrade("upgrade-a"); active != 1 || !errors.Is(err, ErrWorkInProgress) {
		t.Fatalf("CloseForUpgrade() with detached work = (%d, %v), want (1, ErrWorkInProgress)", active, err)
	}
	lease.release()
	if got := gate.Snapshot(); got.ActiveWork != 0 {
		t.Fatalf("snapshot after detached work settled = %+v, want no active work", got)
	}
}

func TestServiceExecutionHoldsWorkAdmissionLease(t *testing.T) {
	gate := NewWorkAdmission()
	started := make(chan struct{})
	finish := make(chan struct{})
	service := NewService(nil).WithWorkAdmission(gate).WithSprout(SproutOperations{
		Run: func(context.Context, SproutSpec) (SproutRunReport, error) {
			close(started)
			<-finish
			return SproutRunReport{}, nil
		},
	})
	done := make(chan error, 1)
	go func() {
		_, err := service.SproutRun(context.Background(), SproutRunInput{Transcript: "work", Substrate: "core"})
		done <- err
	}()
	<-started
	if got := gate.Snapshot(); got.ActiveWork != 1 {
		t.Fatalf("active work while Sprout runs = %+v, want one", got)
	}
	if active, err := gate.CloseForUpgrade("upgrade-a"); active != 1 || !errors.Is(err, ErrWorkInProgress) {
		t.Fatalf("CloseForUpgrade() while Sprout runs = (%d, %v), want (1, ErrWorkInProgress)", active, err)
	}
	close(finish)
	if err := <-done; err != nil {
		t.Fatalf("SproutRun: %v", err)
	}
	if _, err := gate.CloseForUpgrade("upgrade-a"); err != nil {
		t.Fatalf("CloseForUpgrade() after Sprout completed: %v", err)
	}
	if _, err := service.SproutRun(context.Background(), SproutRunInput{Transcript: "later", Substrate: "core"}); !errors.Is(err, ErrWorkAdmissionClosed) {
		t.Fatalf("SproutRun after successful check = %v, want ErrWorkAdmissionClosed", err)
	}
}

func TestWorkAdmissionOnlyOwnerCanResumeGate(t *testing.T) {
	gate := NewWorkAdmission()
	if _, err := gate.CloseForUpgrade("upgrade-a"); err != nil {
		t.Fatalf("CloseForUpgrade(): %v", err)
	}
	if err := gate.Resume("upgrade-b"); !errors.Is(err, ErrWorkAdmissionOwnership) {
		t.Fatalf("Resume() from competing operation = %v, want ownership error", err)
	}
	if got := gate.Snapshot(); got.State != "closed" || got.ActiveWork != 0 {
		t.Fatalf("snapshot after competing resume = %+v, want still closed", got)
	}
	if _, err := gate.CloseForUpgrade("upgrade-b"); !errors.Is(err, ErrWorkAdmissionAlreadyClosed) {
		t.Fatalf("competing CloseForUpgrade() = %v, want already-closed error", err)
	}
	if err := gate.Resume("upgrade-a"); err != nil {
		t.Fatalf("Resume() from owner = %v", err)
	}
	if got := gate.Snapshot(); got.State != "open" {
		t.Fatalf("snapshot after owner resume = %+v, want open", got)
	}
}

func TestWorkAdmissionExclusiveExcludesExecutionUpgradeAndPeers(t *testing.T) {
	gate := NewWorkAdmission()

	// Active execution blocks exclusive mutation.
	execLease, err := gate.admit()
	if err != nil {
		t.Fatalf("admit execution: %v", err)
	}
	if _, err := gate.admitExclusive(); !errors.Is(err, ErrWorkAdmissionActive) {
		t.Fatalf("admitExclusive during active execution = %v, want ErrWorkAdmissionActive", err)
	}
	execLease.release()

	// Exclusive mutation blocks new execution, competing mutation, and upgrade quiescence.
	mutLease, err := gate.admitExclusive()
	if err != nil {
		t.Fatalf("admitExclusive when idle: %v", err)
	}
	if _, err := gate.admit(); !errors.Is(err, ErrWorkAdmissionActive) {
		t.Fatalf("admit during exclusive mutation = %v, want ErrWorkAdmissionActive", err)
	}
	if _, err := gate.admitExclusive(); !errors.Is(err, ErrWorkAdmissionActive) {
		t.Fatalf("competing admitExclusive = %v, want ErrWorkAdmissionActive", err)
	}
	if active, err := gate.CloseForUpgrade("upgrade-a"); active != 1 || !errors.Is(err, ErrWorkInProgress) {
		t.Fatalf("CloseForUpgrade during exclusive mutation = (%d, %v), want (1, ErrWorkInProgress)", active, err)
	}
	mutLease.release()

	// Upgrade quiescence blocks exclusive mutation until owner resumes.
	if _, err := gate.CloseForUpgrade("upgrade-a"); err != nil {
		t.Fatalf("CloseForUpgrade after mutation release: %v", err)
	}
	if _, err := gate.admitExclusive(); !errors.Is(err, ErrWorkAdmissionClosed) {
		t.Fatalf("admitExclusive during upgrade quiescence = %v, want ErrWorkAdmissionClosed", err)
	}
	if err := gate.Resume("upgrade-a"); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	afterLease, err := gate.admitExclusive()
	if err != nil {
		t.Fatalf("admitExclusive after resume: %v", err)
	}
	afterLease.release()
}
