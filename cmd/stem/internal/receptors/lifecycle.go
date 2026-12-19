package receptors

import (
	"context"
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
	writeJSON(w, http.StatusOK, response)
}
