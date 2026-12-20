package receptors

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/opentendril/opentendril/cmd/stem/internal/core"
)

const maxWorkspaceRequestBodyBytes = 64 * 1024

type workspaceLifecycle interface {
	InspectRunWorkspace(context.Context, core.RunWorkspaceInput) (core.RunWorkspaceReport, error)
	ReconcileRunWorkspace(context.Context, core.RunWorkspaceInput) (core.RunWorkspaceResult, error)
	AbandonRunWorkspaceConfirmed(context.Context, core.RunWorkspaceAbandonInput, core.RunWorkspaceReport) (core.RunWorkspaceResult, error)
	InspectDelegatedWorkspace(context.Context, core.DelegatedWorkspaceInput) (core.DelegatedWorkspaceReport, error)
	AbandonDelegatedWorkspaceConfirmed(context.Context, core.DelegatedWorkspaceAbandonInput, core.DelegatedWorkspaceReport) (core.DelegatedWorkspaceAbandonResult, error)
}

// WorkspaceHandler is the private Botanist REST adapter for workspace
// inspection, Core-gated reconciliation, and clean confirmed abandonment.
// Policy and safety decisions remain in Stem Core and Conductor.
type WorkspaceHandler struct {
	service workspaceLifecycle
}

// NewWorkspaceHandler constructs the private Botanist workspace adapter.
func NewWorkspaceHandler(service workspaceLifecycle) *WorkspaceHandler {
	return &WorkspaceHandler{service: service}
}

// Routes returns the five approved Botanist-only workspace lifecycle routes.
// Callers must mount them on the Botanist authentication lane only.
func (h *WorkspaceHandler) Routes() []Route {
	return []Route{
		{"GET /v1/lifecycle/run-workspaces/{allocationRunId}", h.inspectRunWorkspace},
		{"POST /v1/lifecycle/run-workspaces/{allocationRunId}/reconcile", h.reconcileRunWorkspace},
		{"POST /v1/lifecycle/run-workspaces/{allocationRunId}/abandon", h.abandonRunWorkspace},
		{"POST /v1/lifecycle/delegated-workspaces/inspect", h.inspectDelegatedWorkspace},
		{"POST /v1/lifecycle/delegated-workspaces/abandon", h.abandonDelegatedWorkspace},
	}
}

func (h *WorkspaceHandler) inspectRunWorkspace(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h == nil || h.service == nil {
		http.Error(w, "workspace lifecycle operation is not wired", http.StatusServiceUnavailable)
		return
	}
	allocationRunID, err := exactAllocationRunIDParam(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	report, err := h.service.InspectRunWorkspace(r.Context(), core.RunWorkspaceInput{AllocationRunID: allocationRunID})
	if err != nil {
		writeWorkspaceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (h *WorkspaceHandler) reconcileRunWorkspace(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h == nil || h.service == nil {
		http.Error(w, "workspace lifecycle operation is not wired", http.StatusServiceUnavailable)
		return
	}
	allocationRunID, err := exactAllocationRunIDParam(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var empty struct{}
	if err := decodeWorkspaceJSON(w, r, &empty, true); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	result, err := h.service.ReconcileRunWorkspace(r.Context(), core.RunWorkspaceInput{AllocationRunID: allocationRunID})
	if err != nil {
		writeWorkspaceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

type runWorkspaceAbandonRequest struct {
	Confirm  bool                     `json:"confirm"`
	Expected *core.RunWorkspaceReport `json:"expected"`
}

func (h *WorkspaceHandler) abandonRunWorkspace(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h == nil || h.service == nil {
		http.Error(w, "workspace lifecycle operation is not wired", http.StatusServiceUnavailable)
		return
	}
	allocationRunID, err := exactAllocationRunIDParam(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var req runWorkspaceAbandonRequest
	if err := decodeWorkspaceJSON(w, r, &req, false); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !req.Confirm {
		http.Error(w, core.ErrWorkspaceConfirmationRequired.Error(), http.StatusBadRequest)
		return
	}
	if req.Expected == nil {
		http.Error(w, "confirmed target evidence is required; inspect the workspace first", http.StatusBadRequest)
		return
	}
	if req.Expected.AllocationRunID != allocationRunID {
		http.Error(w, "confirmed allocation RunID does not match requested target", http.StatusBadRequest)
		return
	}
	result, err := h.service.AbandonRunWorkspaceConfirmed(r.Context(), core.RunWorkspaceAbandonInput{
		AllocationRunID: allocationRunID,
		Confirm:         req.Confirm,
	}, *req.Expected)
	if err != nil {
		writeWorkspaceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *WorkspaceHandler) inspectDelegatedWorkspace(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h == nil || h.service == nil {
		http.Error(w, "workspace lifecycle operation is not wired", http.StatusServiceUnavailable)
		return
	}
	var req core.DelegatedWorkspaceInput
	if err := decodeWorkspaceJSON(w, r, &req, false); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := validateExactDelegatedIdentity(req.Pollen, req.Substrate); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	report, err := h.service.InspectDelegatedWorkspace(r.Context(), req)
	if err != nil {
		writeWorkspaceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

type delegatedWorkspaceAbandonRequest struct {
	Pollen    string                         `json:"pollen"`
	Substrate string                         `json:"substrate"`
	Confirm   bool                           `json:"confirm"`
	Expected  *core.DelegatedWorkspaceReport `json:"expected"`
}

func (h *WorkspaceHandler) abandonDelegatedWorkspace(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h == nil || h.service == nil {
		http.Error(w, "workspace lifecycle operation is not wired", http.StatusServiceUnavailable)
		return
	}
	var req delegatedWorkspaceAbandonRequest
	if err := decodeWorkspaceJSON(w, r, &req, false); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := validateExactDelegatedIdentity(req.Pollen, req.Substrate); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !req.Confirm {
		http.Error(w, core.ErrWorkspaceConfirmationRequired.Error(), http.StatusBadRequest)
		return
	}
	if req.Expected == nil {
		http.Error(w, "confirmed target evidence is required; inspect the workspace first", http.StatusBadRequest)
		return
	}
	if req.Expected.Pollen != req.Pollen || req.Expected.Substrate != req.Substrate {
		http.Error(w, "confirmed Pollen and Substrate do not match requested target", http.StatusBadRequest)
		return
	}
	result, err := h.service.AbandonDelegatedWorkspaceConfirmed(r.Context(), core.DelegatedWorkspaceAbandonInput{
		Pollen:    req.Pollen,
		Substrate: req.Substrate,
		Confirm:   req.Confirm,
	}, *req.Expected)
	if err != nil {
		writeWorkspaceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func exactAllocationRunIDParam(r *http.Request) (string, error) {
	id := r.PathValue("allocationRunId")
	if id == "" || id != strings.TrimSpace(id) || id == "." || id == ".." || strings.ContainsAny(id, "/\\\x00") {
		return "", fmt.Errorf("%w: exact allocation RunID is required", core.ErrWorkspaceInvalidIdentity)
	}
	return id, nil
}

func validateExactDelegatedIdentity(pollen, substrate string) error {
	if strings.TrimSpace(pollen) == "" || strings.TrimSpace(substrate) == "" ||
		pollen != strings.TrimSpace(pollen) || substrate != strings.TrimSpace(substrate) {
		return fmt.Errorf("%w: exact Pollen and Substrate identifiers are required", core.ErrWorkspaceInvalidIdentity)
	}
	return nil
}

func decodeWorkspaceJSON(w http.ResponseWriter, r *http.Request, target any, allowEmpty bool) error {
	if r.Body == nil {
		if allowEmpty {
			return nil
		}
		return errors.New("request body is required")
	}
	limited := http.MaxBytesReader(w, r.Body, maxWorkspaceRequestBodyBytes)
	raw, err := io.ReadAll(limited)
	if err != nil {
		return errors.New("invalid or oversized workspace request body")
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		if allowEmpty {
			return nil
		}
		return errors.New("request body is required")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("invalid workspace request: %w", err)
	}
	var trailing struct{}
	if err := decoder.Decode(&trailing); err != io.EOF {
		return errors.New("invalid workspace request: unexpected trailing data")
	}
	return nil
}

func writeWorkspaceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, core.ErrWorkspaceBotanistOnly):
		http.Error(w, err.Error(), http.StatusForbidden)
	case errors.Is(err, core.ErrWorkspaceInvalidIdentity),
		errors.Is(err, core.ErrWorkspaceConfirmationRequired):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, core.ErrWorkspaceNotFound):
		http.Error(w, err.Error(), http.StatusNotFound)
	case errors.Is(err, core.ErrWorkAdmissionClosed),
		errors.Is(err, core.ErrWorkspaceNotWired):
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
	case errors.Is(err, core.ErrWorkAdmissionActive),
		errors.Is(err, core.ErrWorkspaceEvidenceChanged),
		errors.Is(err, core.ErrWorkspaceDirty),
		errors.Is(err, core.ErrWorkspaceCleanlinessUnknown),
		errors.Is(err, core.ErrWorkspaceUnverified):
		http.Error(w, err.Error(), http.StatusConflict)
	default:
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
