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
	if active, err := gate.CloseForUpgrade(); active != 1 || !errors.Is(err, ErrWorkInProgress) {
		t.Fatalf("CloseForUpgrade() = (%d, %v), want (1, ErrWorkInProgress)", active, err)
	}
	if got := gate.Snapshot(); got.State != "open" || got.ActiveWork != 1 {
		t.Fatalf("snapshot after busy refusal = %+v, want open with one active item", got)
	}
	lease.release()
	if active, err := gate.CloseForUpgrade(); active != 0 || err != nil {
		t.Fatalf("CloseForUpgrade() after settlement = (%d, %v), want (0, nil)", active, err)
	}
	if _, err := gate.admit(); !errors.Is(err, ErrWorkAdmissionClosed) {
		t.Fatalf("admission after successful close = %v, want ErrWorkAdmissionClosed", err)
	}
	gate.Resume()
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
	if active, err := gate.CloseForUpgrade(); active != 1 || !errors.Is(err, ErrWorkInProgress) {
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
	if active, err := gate.CloseForUpgrade(); active != 1 || !errors.Is(err, ErrWorkInProgress) {
		t.Fatalf("CloseForUpgrade() while Sprout runs = (%d, %v), want (1, ErrWorkInProgress)", active, err)
	}
	close(finish)
	if err := <-done; err != nil {
		t.Fatalf("SproutRun: %v", err)
	}
	if _, err := gate.CloseForUpgrade(); err != nil {
		t.Fatalf("CloseForUpgrade() after Sprout completed: %v", err)
	}
	if _, err := service.SproutRun(context.Background(), SproutRunInput{Transcript: "later", Substrate: "core"}); !errors.Is(err, ErrWorkAdmissionClosed) {
		t.Fatalf("SproutRun after successful check = %v, want ErrWorkAdmissionClosed", err)
	}
}
