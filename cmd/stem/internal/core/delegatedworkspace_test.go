package core

import (
	"context"
	"errors"
	"testing"
)

func TestDelegatedWorkspaceControlPlaneRejectsPollinatorAndRequiresConfirmation(t *testing.T) {
	called := 0
	service := NewService(nil).WithDelegatedWorkspace(DelegatedWorkspaceOperations{
		Inspect: func(_ context.Context, _ DelegatedWorkspaceTargetSpec) (DelegatedWorkspaceReport, error) {
			called++
			return DelegatedWorkspaceReport{Pollen: "claude"}, nil
		},
		Abandon: func(_ context.Context, _ DelegatedWorkspaceTargetSpec, _ bool) (DelegatedWorkspaceAbandonResult, error) {
			called++
			return DelegatedWorkspaceAbandonResult{WorktreeRemoved: true}, nil
		},
	})
	input := DelegatedWorkspaceInput{Pollen: "claude", Substrate: "core"}
	if _, err := service.InspectDelegatedWorkspace(WithPollen(context.Background(), "claude"), input); err == nil {
		t.Fatal("Pollinator inspection was accepted")
	}
	if _, err := service.AbandonDelegatedWorkspace(WithPollen(context.Background(), "claude"), DelegatedWorkspaceAbandonInput{
		Pollen: "claude", Substrate: "core", Confirm: true,
	}); err == nil {
		t.Fatal("Pollinator abandonment was accepted")
	}
	if _, err := service.AbandonDelegatedWorkspace(context.Background(), DelegatedWorkspaceAbandonInput{
		Pollen: "claude", Substrate: "core",
	}); err == nil {
		t.Fatal("abandonment without explicit confirmation was accepted")
	}
	if called != 0 {
		t.Fatalf("control-plane port was called %d times for rejected requests", called)
	}

	if _, err := service.InspectDelegatedWorkspace(context.Background(), input); err != nil {
		t.Fatalf("Botanist inspection was refused: %v", err)
	}
	if called != 1 {
		t.Fatalf("Botanist inspect calls = %d, want one", called)
	}
	for _, capability := range service.Capabilities() {
		if capability.Name == "workspace.inspect" || capability.Name == "workspace.abandon" {
			t.Fatalf("Botanist control-plane operation leaked into governed registry: %s", capability.Name)
		}
	}
}

func TestAbandonDelegatedWorkspaceConfirmedEnforcesCleanPortAndAdmission(t *testing.T) {
	forceCalls := 0
	cleanCalls := 0
	gate := NewWorkAdmission()
	expected := DelegatedWorkspaceReport{
		Pollen: "claude", Substrate: "core", Repository: "/repo/core",
		Path: "/tendril/workspaces/core/claude", CurrentBranch: "tendril/claude/work",
		Head: "abc123", Clean: true, CleanKnown: true, WorkspaceVerified: true,
	}
	in := DelegatedWorkspaceAbandonInput{Pollen: "claude", Substrate: "core", Confirm: true}

	// Never falls back to force-capable Abandon port.
	unwired := NewService(nil).WithWorkAdmission(gate).WithDelegatedWorkspace(DelegatedWorkspaceOperations{
		Abandon: func(context.Context, DelegatedWorkspaceTargetSpec, bool) (DelegatedWorkspaceAbandonResult, error) {
			forceCalls++
			return DelegatedWorkspaceAbandonResult{WorktreeRemoved: true}, nil
		},
	})
	if _, err := unwired.AbandonDelegatedWorkspaceConfirmed(context.Background(), in, expected); !errors.Is(err, ErrWorkspaceNotWired) {
		t.Fatalf("unwired AbandonClean = %v, want ErrWorkspaceNotWired", err)
	}
	if forceCalls != 0 {
		t.Fatalf("confirmed abandon fell back to force-capable port (%d calls)", forceCalls)
	}

	service := NewService(nil).WithWorkAdmission(gate).WithDelegatedWorkspace(DelegatedWorkspaceOperations{
		Abandon: func(context.Context, DelegatedWorkspaceTargetSpec, bool) (DelegatedWorkspaceAbandonResult, error) {
			forceCalls++
			return DelegatedWorkspaceAbandonResult{}, nil
		},
		AbandonClean: func(_ context.Context, target DelegatedWorkspaceTargetSpec, got DelegatedWorkspaceReport, confirm bool) (DelegatedWorkspaceAbandonResult, error) {
			cleanCalls++
			if !confirm || target.Pollen != "claude" || target.Substrate != "core" || got != expected {
				t.Fatalf("unexpected AbandonClean arguments: %+v %+v %v", target, got, confirm)
			}
			return DelegatedWorkspaceAbandonResult{Report: got, WorktreeRemoved: true, BranchPreserved: true}, nil
		},
	})

	if _, err := service.AbandonDelegatedWorkspaceConfirmed(WithPollen(context.Background(), "claude"), in, expected); !errors.Is(err, ErrWorkspaceBotanistOnly) {
		t.Fatalf("Pollinator = %v, want ErrWorkspaceBotanistOnly", err)
	}
	badID := in
	badID.Pollen = " claude"
	if _, err := service.AbandonDelegatedWorkspaceConfirmed(context.Background(), badID, expected); !errors.Is(err, ErrWorkspaceInvalidIdentity) {
		t.Fatalf("whitespace Pollen = %v, want ErrWorkspaceInvalidIdentity", err)
	}
	wrongExpected := expected
	wrongExpected.Substrate = "other"
	if _, err := service.AbandonDelegatedWorkspaceConfirmed(context.Background(), in, wrongExpected); !errors.Is(err, ErrWorkspaceInvalidIdentity) {
		t.Fatalf("mismatched expected Substrate = %v, want ErrWorkspaceInvalidIdentity", err)
	}
	unconfirmed := in
	unconfirmed.Confirm = false
	if _, err := service.AbandonDelegatedWorkspaceConfirmed(context.Background(), unconfirmed, expected); !errors.Is(err, ErrWorkspaceConfirmationRequired) {
		t.Fatalf("unconfirmed = %v, want ErrWorkspaceConfirmationRequired", err)
	}

	// Active execution blocks abandonment.
	execLease, err := gate.admit()
	if err != nil {
		t.Fatalf("admit: %v", err)
	}
	if _, err := service.AbandonDelegatedWorkspaceConfirmed(context.Background(), in, expected); !errors.Is(err, ErrWorkAdmissionActive) {
		t.Fatalf("during active execution = %v, want ErrWorkAdmissionActive", err)
	}
	execLease.release()

	// Upgrade quiescence blocks abandonment.
	if _, err := gate.CloseForUpgrade("upgrade-owner"); err != nil {
		t.Fatalf("close for upgrade: %v", err)
	}
	if _, err := service.AbandonDelegatedWorkspaceConfirmed(context.Background(), in, expected); !errors.Is(err, ErrWorkAdmissionClosed) {
		t.Fatalf("during upgrade quiescence = %v, want ErrWorkAdmissionClosed", err)
	}
	if err := gate.Resume("upgrade-owner"); err != nil {
		t.Fatalf("resume: %v", err)
	}
	if cleanCalls != 0 || forceCalls != 0 {
		t.Fatalf("refused requests invoked ports: clean=%d force=%d", cleanCalls, forceCalls)
	}

	res, err := service.AbandonDelegatedWorkspaceConfirmed(context.Background(), in, expected)
	if err != nil || !res.WorktreeRemoved || !res.BranchPreserved || cleanCalls != 1 || forceCalls != 0 {
		t.Fatalf("confirmed abandon = %+v err=%v clean=%d force=%d", res, err, cleanCalls, forceCalls)
	}
}
