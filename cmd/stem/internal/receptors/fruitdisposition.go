package receptors

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/opentendril/opentendril/cmd/stem/internal/core"
)

const maxFruitDispositionRequestBodyBytes = 64 * 1024

type fruitDispositionService interface {
	RecordFruitDisposition(context.Context, core.FruitDispositionInput) (core.FruitDispositionResult, error)
}

// FruitDispositionHandler is the private Botanist REST adapter for explicit
// Fruit review disposition and archival. Policy, authorization, fresh evidence
// validation, and persistence remain in Stem Core and HistoryDB.
type FruitDispositionHandler struct {
	service fruitDispositionService
}

// NewFruitDispositionHandler creates the private Botanist Fruit disposition
// adapter.
func NewFruitDispositionHandler(service fruitDispositionService) *FruitDispositionHandler {
	return &FruitDispositionHandler{service: service}
}

// Routes returns the single approved private Botanist route for Fruit
// disposition mutation. Callers must mount it on the Botanist lane only.
func (h *FruitDispositionHandler) Routes() []Route {
	return []Route{
		{"POST /v1/lifecycle/fruit/{fruitId}/disposition", h.recordDisposition},
	}
}

type fruitDispositionRequest struct {
	Disposition                   string                         `json:"disposition"`
	Confirm                       bool                           `json:"confirm"`
	AcknowledgeGitStateUnverified bool                           `json:"acknowledgeGitStateUnverified"`
	Expected                      *core.FruitDispositionExpected `json:"expected"`
}

func (h *FruitDispositionHandler) recordDisposition(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h == nil || h.service == nil {
		http.Error(w, core.ErrFruitDispositionNotWired.Error(), http.StatusServiceUnavailable)
		return
	}
	fruitID := r.PathValue("fruitId")
	if err := core.ValidateExactFruitID(fruitID); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var req fruitDispositionRequest
	if err := decodeFruitDispositionJSON(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !req.Confirm {
		http.Error(w, core.ErrFruitConfirmationRequired.Error(), http.StatusBadRequest)
		return
	}
	if req.Expected == nil {
		http.Error(w, "confirmed target evidence is required", http.StatusBadRequest)
		return
	}
	result, err := h.service.RecordFruitDisposition(r.Context(), core.FruitDispositionInput{
		FruitID:                       fruitID,
		Disposition:                   req.Disposition,
		Confirm:                       req.Confirm,
		AcknowledgeGitStateUnverified: req.AcknowledgeGitStateUnverified,
		Expected:                      *req.Expected,
	})
	if err != nil {
		writeFruitDispositionError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func decodeFruitDispositionJSON(w http.ResponseWriter, r *http.Request, target any) error {
	if r.Body == nil {
		return errors.New("request body is required")
	}
	limited := http.MaxBytesReader(w, r.Body, maxFruitDispositionRequestBodyBytes)
	raw, err := io.ReadAll(limited)
	if err != nil {
		return errors.New("invalid or oversized Fruit disposition request body")
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return errors.New("request body is required")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("invalid Fruit disposition request: %w", err)
	}
	var trailing struct{}
	if err := decoder.Decode(&trailing); err != io.EOF {
		return errors.New("invalid Fruit disposition request: unexpected trailing data")
	}
	return nil
}

func writeFruitDispositionError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, core.ErrFruitDispositionBotanistOnly):
		http.Error(w, err.Error(), http.StatusForbidden)
	case errors.Is(err, core.ErrFruitInvalidIdentity),
		errors.Is(err, core.ErrFruitInvalidDisposition),
		errors.Is(err, core.ErrFruitConfirmationRequired),
		errors.Is(err, core.ErrFruitUnknownAckRequired):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, core.ErrFruitNotFound):
		http.Error(w, err.Error(), http.StatusNotFound)
	case errors.Is(err, core.ErrFruitConfirmationStale),
		errors.Is(err, core.ErrFruitDispositionConflict),
		errors.Is(err, core.ErrWorkAdmissionActive):
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, core.ErrWorkAdmissionClosed),
		errors.Is(err, core.ErrFruitInventoryNotWired),
		errors.Is(err, core.ErrFruitDispositionNotWired):
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
	default:
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
