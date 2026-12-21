package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"

	"github.com/opentendril/opentendril/cmd/stem/internal/core"
)

func TestGitDeliveryErrorEncodingPreservesStructuredResult(t *testing.T) {
	cases := []struct {
		name   string
		result any
		check  func(t *testing.T, result json.RawMessage)
	}{
		{
			name: "confirmed api publication with failed reconciliation",
			result: core.GitCommitResult{
				Status: "failed", CommitHash: "published-sha", CommitMode: "api",
				PublicationState: "confirmed", ReconciliationState: "failed", DeliveryAction: "none",
			},
			check: func(t *testing.T, raw json.RawMessage) {
				var got core.GitCommitResult
				if err := json.Unmarshal(raw, &got); err != nil {
					t.Fatal(err)
				}
				if got.CommitHash != "published-sha" || got.CommitMode != "api" || got.PublicationState != "confirmed" || got.ReconciliationState != "failed" || got.DeliveryAction != "none" {
					t.Fatalf("result = %+v", got)
				}
			},
		},
		{
			name:   "uncertain push",
			result: core.GitPushResult{Status: "uncertain", Branch: "feat/push", PublicationState: "unknown", DeliveryAction: "verify-publication"},
			check: func(t *testing.T, raw json.RawMessage) {
				var got core.GitPushResult
				if err := json.Unmarshal(raw, &got); err != nil {
					t.Fatal(err)
				}
				if got.Status != "uncertain" || got.Branch != "feat/push" || got.PublicationState != "unknown" || got.DeliveryAction != "verify-publication" {
					t.Fatalf("result = %+v", got)
				}
			},
		},
		{
			name:   "deterministic push refusal",
			result: core.GitPushResult{Status: "failed", Branch: "main", PublicationState: "not-published", DeliveryAction: "correct-request"},
			check: func(t *testing.T, raw json.RawMessage) {
				var got core.GitPushResult
				if err := json.Unmarshal(raw, &got); err != nil {
					t.Fatal(err)
				}
				if got.Status != "failed" || got.PublicationState != "not-published" || got.DeliveryAction != "correct-request" {
					t.Fatalf("result = %+v", got)
				}
			},
		},
		{
			name:   "genuinely retryable push refusal",
			result: core.GitPushResult{Status: "failed", Branch: "feat/push", PublicationState: "not-published", DeliveryAction: "retry-push"},
			check: func(t *testing.T, raw json.RawMessage) {
				var got core.GitPushResult
				if err := json.Unmarshal(raw, &got); err != nil {
					t.Fatal(err)
				}
				if got.Status != "failed" || got.PublicationState != "not-published" || got.DeliveryAction != "retry-push" {
					t.Fatalf("result = %+v", got)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buffer bytes.Buffer
			if err := writeGitDeliveryError(&buffer, errors.New("delivery operation failed"), tc.result); err != nil {
				t.Fatalf("encode delivery error: %v", err)
			}
			var envelope struct {
				Error  string          `json:"error"`
				Result json.RawMessage `json:"result"`
			}
			if err := json.Unmarshal(buffer.Bytes(), &envelope); err != nil {
				t.Fatalf("decode delivery error: %v", err)
			}
			if envelope.Error == "" || len(envelope.Result) == 0 {
				t.Fatalf("envelope = %+v, want error and structured result", envelope)
			}
			tc.check(t, envelope.Result)
		})
	}
}
