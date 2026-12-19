package receptors

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/opentendril/opentendril/cmd/stem/internal/core"
	"github.com/opentendril/opentendril/internal/release"
)

type lifecycleObserver interface {
	ObserveLifecycleInventory(context.Context) (core.LifecycleInventory, error)
}

// LifecycleHandler is the private Botanist adapter for the read-only
// lifecycle inventory. It does not classify evidence or mutate lifecycle state.
type LifecycleHandler struct {
	observer        lifecycleObserver
	releaseObserver interface{ Snapshot() release.Observation }
	workAdmission   *core.WorkAdmission
}

// NewLifecycleHandler creates the inventory adapter over a Core view.
func NewLifecycleHandler(observer lifecycleObserver) *LifecycleHandler {
	return &LifecycleHandler{observer: observer}
}

// WithReleaseObserver includes the Stem's read-only release observation in the
// existing Botanist lifecycle view. It does not add an installation route.
func (h *LifecycleHandler) WithReleaseObserver(observer interface{ Snapshot() release.Observation }) *LifecycleHandler {
	if h != nil {
		h.releaseObserver = observer
	}
	return h
}

// WithWorkAdmission includes the Stem-owned work lifecycle state and permits
// Botanist-only upgrade quiescence. This controller is deliberately not a
// capability and is never mounted on Pollinator-facing adapters.
func (h *LifecycleHandler) WithWorkAdmission(admission *core.WorkAdmission) *LifecycleHandler {
	if h != nil {
		h.workAdmission = admission
	}
	return h
}

// Handle returns the Core LifecycleInventory contract unchanged.
func (h *LifecycleHandler) Handle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h == nil || h.observer == nil {
		http.Error(w, "lifecycle inventory unavailable: observation is not wired", http.StatusServiceUnavailable)
		return
	}
	inventory, err := h.observer.ObserveLifecycleInventory(r.Context())
	if err != nil {
		if errors.Is(err, core.ErrLifecycleInventoryBotanistOnly) {
			http.Error(w, "lifecycle inventory unavailable: "+err.Error(), http.StatusForbidden)
			return
		}
		http.Error(w, "lifecycle inventory unavailable: "+err.Error(), http.StatusServiceUnavailable)
		return
	}
	response := struct {
		core.LifecycleInventory
		Release *release.Observation `json:"release,omitempty"`
	}{LifecycleInventory: inventory}
	if h.releaseObserver != nil {
		observation := h.releaseObserver.Snapshot()
		response.Release = &observation
	}
	if h.workAdmission != nil {
		admission := h.workAdmission.Snapshot()
		response.LifecycleInventory.WorkAdmission = &admission
	}
	writeJSON(w, http.StatusOK, response)
}

// HandleWorkAdmission is the Botanist-only maintenance control used by the
// root-owned installer entrypoint. A close request atomically blocks new Core
// execution before inspecting active work; a busy refusal reopens admission.
func (h *LifecycleHandler) HandleWorkAdmission(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h == nil || h.workAdmission == nil {
		http.Error(w, "work admission control is not wired", http.StatusServiceUnavailable)
		return
	}
	var request struct {
		Action     string `json:"action"`
		OwnerToken string `json:"ownerToken"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid work admission request", http.StatusBadRequest)
		return
	}
	if len(request.OwnerToken) != 64 {
		http.Error(w, "ownerToken must be a 256-bit hexadecimal value", http.StatusBadRequest)
		return
	}
	if _, err := hex.DecodeString(request.OwnerToken); err != nil {
		http.Error(w, "ownerToken must be a 256-bit hexadecimal value", http.StatusBadRequest)
		return
	}
	switch request.Action {
	case "close":
		active, err := h.workAdmission.CloseForUpgrade(request.OwnerToken)
		if err != nil {
			state := h.workAdmission.Snapshot()
			writeJSON(w, http.StatusConflict, struct {
				Error string `json:"error"`
				core.WorkAdmissionSnapshot
			}{Error: err.Error(), WorkAdmissionSnapshot: state})
			return
		}
		writeJSON(w, http.StatusOK, core.WorkAdmissionSnapshot{State: "closed", ActiveWork: active})
	case "open":
		if err := h.workAdmission.Resume(request.OwnerToken); err != nil {
			writeJSON(w, http.StatusConflict, struct {
				Error string `json:"error"`
				core.WorkAdmissionSnapshot
			}{Error: err.Error(), WorkAdmissionSnapshot: h.workAdmission.Snapshot()})
			return
		}
		writeJSON(w, http.StatusOK, h.workAdmission.Snapshot())
	default:
		http.Error(w, "action must be close or open", http.StatusBadRequest)
	}
}
