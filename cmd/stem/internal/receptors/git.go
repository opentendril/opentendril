package receptors

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/opentendril/opentendril/cmd/stem/internal/core"
	"github.com/opentendril/opentendril/cmd/stem/internal/session"
)

// GitHandler is the REST adapter for the governed git capability family.
// Exactly like StomaHandler, it translates HTTP to and from the
// transport-free core.Core and holds no business logic.
//
// POST /v1/git/commit commits the current state of a substrate's workspace
// under the substrate's configured commit identity; /v1/git/push publishes the
// branch; /v1/git/pr opens the pull request. Delegated invocations (marked with
// PollenHeader) are gated per-invocation by the delegation
// authorizer, each against its own operation-class; a request without the
// marker follows the plain bearer-authenticated path.
type GitHandler struct {
	core core.Core
	// delegation gates *delegated* invocations against the active grants. A
	// nil gate denies every delegated invocation; requests without the header
	// are untouched.
	delegation *DelegationGate
	// registered accumulates the governed capability names actually mounted by
	// Register, so Capabilities() reflects the wired routes (not the canonical
	// list). This is the independence the parity coverage test relies on.
	registered []string
}

func writeGitDeliveryError(w http.ResponseWriter, err error, result any, status int) {
	writeJSON(w, status, map[string]any{"error": err.Error(), "result": result})
}

// NewGitHandler creates the git REST surface over the shared Core.
func NewGitHandler(coreSvc core.Core) *GitHandler {
	return &GitHandler{core: coreSvc}
}

// WithDelegation wires the delegation gate onto the handler and returns it
// for chaining.
func (h *GitHandler) WithDelegation(gate *DelegationGate) *GitHandler {
	h.delegation = gate
	return h
}

// governedRoutes is the single table of git-capability routes this adapter
// wires (same contract as StomaHandler.governedRoutes).
func (h *GitHandler) governedRoutes() []governedRoute {
	return []governedRoute{
		{"POST /v1/git/continue", core.CapGitContinue, h.continueWorkspace},
		{"POST /v1/git/fetch", core.CapGitFetch, h.fetch},
		{"POST /v1/git/apply", core.CapGitApply, h.apply},
		{"POST /v1/git/commit", core.CapGitCommit, h.commit},
		{"POST /v1/git/push", core.CapGitPush, h.push},
		{"POST /v1/git/pr", core.CapGitPR, h.pullRequest},
		{"POST /v1/git/pr-update", core.CapGitPRUpdate, h.updatePullRequest},
		{"POST /v1/git/branch", core.CapGitBranch, h.branch},
		{"POST /v1/git/status", core.CapGitStatus, h.status},
		{"POST /v1/git/branches", core.CapGitBranchList, h.branchList},
		{"POST /v1/git/prune", core.CapGitPrune, h.prune},
	}
}

// continueWorkspace decodes the exact Substrate and feature branch, obtains
// trusted Pollen identity, authorizes the separately grantable medium-impact
// operation, then projects the Core continuation contract.
func (h *GitHandler) continueWorkspace(w http.ResponseWriter, r *http.Request) {
	var req core.GitContinueInput
	if r.Body == nil || r.ContentLength > MaxGitFetchRequestBodyBytes {
		if r.ContentLength > MaxGitFetchRequestBodyBytes {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "invalid request body", http.StatusBadRequest)
		}
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxGitFetchRequestBodyBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "invalid request body", http.StatusBadRequest)
		}
		return
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Substrate) == "" || strings.TrimSpace(req.Branch) == "" {
		http.Error(w, "substrate and branch are required", http.StatusBadRequest)
		return
	}
	if h.delegation == nil {
		http.Error(w, "git.continue requires an authorized Pollinator", http.StatusForbidden)
		return
	}
	pollen, credentialOK := h.delegation.PollenFor(r)
	if !credentialOK || pollen == "" {
		http.Error(w, "git.continue requires an authorized Pollinator", http.StatusForbidden)
		return
	}
	request := core.DelegationRequest{
		Pollen: pollen, OperationClass: core.CapGitContinue,
		Substrate: strings.TrimSpace(req.Substrate), Impact: core.CapabilityImpact(core.CapGitContinue),
	}
	decision := h.delegation.Authorize(request)
	if !decision.Authorized {
		http.Error(w, "delegation denied: "+decision.Reason, http.StatusForbidden)
		return
	}
	ctx := core.WithAuthorizedDelegationRequest(core.WithPollen(r.Context(), pollen), request)
	if strings.TrimSpace(req.Origin) == "" {
		req.Origin = session.OriginREST
	}
	result, err := h.core.GitContinue(ctx, req)
	if err != nil {
		writeCoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// MaxGitFetchRequestBodyBytes bounds the small fixed transport projection.
const MaxGitFetchRequestBodyBytes = 4096

// fetch decodes only the configured Substrate name and adapter metadata,
// authorizes the exact tuple, then projects the single Core fetch contract.
func (h *GitHandler) fetch(w http.ResponseWriter, r *http.Request) {
	var req core.GitFetchInput
	if r.ContentLength > MaxGitFetchRequestBodyBytes {
		http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		return
	}
	if r.Body == nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxGitFetchRequestBodyBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "invalid request body", http.StatusBadRequest)
		}
		return
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Substrate) == "" {
		http.Error(w, "substrate is required", http.StatusBadRequest)
		return
	}
	if h.delegation == nil {
		http.Error(w, "git.fetch requires an authorized Pollinator", http.StatusForbidden)
		return
	}
	pollen, credentialOK := h.delegation.PollenFor(r)
	if !credentialOK || pollen == "" {
		http.Error(w, "git.fetch requires an authorized Pollinator", http.StatusForbidden)
		return
	}
	request := core.DelegationRequest{
		Pollen:         pollen,
		OperationClass: core.CapGitFetch,
		Substrate:      strings.TrimSpace(req.Substrate),
		Impact:         core.CapabilityImpact(core.CapGitFetch),
	}
	decision := h.delegation.Authorize(request)
	if !decision.Authorized {
		http.Error(w, "delegation denied: "+decision.Reason, http.StatusForbidden)
		return
	}
	ctx := core.WithAuthorizedDelegationRequest(core.WithPollen(r.Context(), pollen), request)
	if strings.TrimSpace(req.Origin) == "" {
		req.Origin = session.OriginREST
	}
	result, err := h.core.GitFetch(ctx, req)
	if err != nil {
		writeCoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// MaxGitApplyRequestBodyBytes bounds the JSON envelope for one maximum-size
// git.apply patch, including worst-case UTF-8 JSON string escaping.
const MaxGitApplyRequestBodyBytes = core.MaxGitApplyPatchBytes*6 + 4096

// apply is a transport-only projection: it bounds and decodes the JSON
// envelope, obtains the trusted Pollen, authorizes the exact capability tuple,
// then invokes the canonical Core method.
func (h *GitHandler) apply(w http.ResponseWriter, r *http.Request) {
	var req core.GitApplyInput
	if r.Body == nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if r.ContentLength > MaxGitApplyRequestBodyBytes {
		http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxGitApplyRequestBodyBytes)
	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "invalid request body", http.StatusBadRequest)
		}
		return
	}
	if !utf8.Valid(rawBody) || json.Unmarshal(rawBody, &req) != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Substrate) == "" {
		http.Error(w, "substrate is required", http.StatusBadRequest)
		return
	}

	pollen, credentialOK := h.delegation.PollenFor(r)
	if !credentialOK || pollen == "" {
		http.Error(w, "git.apply requires an authorized Pollinator", http.StatusForbidden)
		return
	}
	request := core.DelegationRequest{
		Pollen:         pollen,
		OperationClass: core.CapGitApply,
		Substrate:      strings.TrimSpace(req.Substrate),
		Impact:         core.CapabilityImpact(core.CapGitApply),
	}
	decision := h.delegation.Authorize(request)
	if !decision.Authorized {
		http.Error(w, "delegation denied: "+decision.Reason, http.StatusForbidden)
		return
	}
	ctx := core.WithAuthorizedDelegationRequest(core.WithPollen(r.Context(), pollen), request)
	if strings.TrimSpace(req.Origin) == "" {
		req.Origin = session.OriginREST
	}
	result, err := h.core.GitApply(ctx, req)
	if err != nil {
		writeCoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// Capabilities reports the governed capability names this REST adapter has
// actually mounted (populated by Register). Read by the parity coverage test.
func (h *GitHandler) Capabilities() []string {
	out := append([]string(nil), h.registered...)
	sort.Strings(out)
	return out
}

// Register mounts the git routes onto the mux, wrapping each handler with the
// provided auth middleware.
func (h *GitHandler) Register(mux *http.ServeMux, auth func(http.HandlerFunc) http.HandlerFunc) {
	if auth == nil {
		auth = func(next http.HandlerFunc) http.HandlerFunc { return next }
	}

	h.registered = h.registered[:0]
	for _, route := range h.governedRoutes() {
		mux.HandleFunc(route.pattern, auth(route.handler))
		h.registered = append(h.registered, route.capability)
	}
}

func (h *GitHandler) commit(w http.ResponseWriter, r *http.Request) {
	var req core.GitCommitInput
	if r.Body != nil && r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
			return
		}
	}
	if strings.TrimSpace(req.Substrate) == "" || strings.TrimSpace(req.Message) == "" {
		http.Error(w, "substrate and message are required", http.StatusBadRequest)
		return
	}

	// A delegated invocation is authorized per-invocation against the active
	// grants; a non-delegated request follows the plain bearer-authenticated
	// path untouched.
	pollen, credentialOK := h.delegation.PollenFor(r)
	if !credentialOK {
		http.Error(w, "delegation denied: unknown or revoked Pollinator credential", http.StatusForbidden)
		return
	}
	if pollen != "" {
		decision := h.delegation.Authorize(core.DelegationRequest{
			Pollen:         pollen,
			OperationClass: core.CapGitCommit,
			Substrate:      strings.TrimSpace(req.Substrate),
			Impact:         core.DelegationImpactMedium,
		})
		if !decision.Authorized {
			http.Error(w, "delegation denied: "+decision.Reason, http.StatusForbidden)
			return
		}
		// The authorized pollen travels onward in the context, never in the
		// request body: it selects the isolated workspace this operation runs
		// in, so a body-supplied pollen would let a caller claim another
		// subject's workspace.
		r = r.WithContext(core.WithPollen(r.Context(), pollen))
	}
	if strings.TrimSpace(req.Origin) == "" {
		req.Origin = session.OriginREST
	}

	result, err := h.core.GitCommit(r.Context(), req)
	if err != nil {
		if result.CommitMode != "" {
			writeGitDeliveryError(w, err, result, http.StatusBadGateway)
			return
		}
		writeCoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *GitHandler) push(w http.ResponseWriter, r *http.Request) {
	var req core.GitPushInput
	if r.Body != nil && r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
			return
		}
	}
	if strings.TrimSpace(req.Substrate) == "" {
		http.Error(w, "substrate is required", http.StatusBadRequest)
		return
	}

	// A delegated invocation is authorized per-invocation against the active
	// grants; a non-delegated request follows the plain bearer-authenticated
	// path untouched.
	pollen, credentialOK := h.delegation.PollenFor(r)
	if !credentialOK {
		http.Error(w, "delegation denied: unknown or revoked Pollinator credential", http.StatusForbidden)
		return
	}
	if pollen != "" {
		decision := h.delegation.Authorize(core.DelegationRequest{
			Pollen:         pollen,
			OperationClass: core.CapGitPush,
			Substrate:      strings.TrimSpace(req.Substrate),
			Impact:         core.DelegationImpactHigh,
		})
		if !decision.Authorized {
			http.Error(w, "delegation denied: "+decision.Reason, http.StatusForbidden)
			return
		}
		// The authorized pollen travels onward in the context, never in the
		// request body: it selects the isolated workspace this operation runs
		// in, so a body-supplied pollen would let a caller claim another
		// subject's workspace.
		r = r.WithContext(core.WithPollen(r.Context(), pollen))
	}
	if strings.TrimSpace(req.Origin) == "" {
		req.Origin = session.OriginREST
	}

	result, err := h.core.GitPush(r.Context(), req)
	if err != nil {
		status := http.StatusBadGateway
		if result.Status == "rejected" {
			status = http.StatusConflict
		}
		writeGitDeliveryError(w, err, result, status)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *GitHandler) pullRequest(w http.ResponseWriter, r *http.Request) {
	var req core.GitPRInput
	if r.Body != nil && r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
			return
		}
	}
	if strings.TrimSpace(req.Substrate) == "" || strings.TrimSpace(req.Title) == "" {
		http.Error(w, "substrate and title are required", http.StatusBadRequest)
		return
	}

	// A delegated invocation is authorized per-invocation against the active
	// grants; a non-delegated request follows the plain bearer-authenticated
	// path untouched. git.pr is its own operation-class, so a grant covering
	// commit and push does not confer it.
	pollen, credentialOK := h.delegation.PollenFor(r)
	if !credentialOK {
		http.Error(w, "delegation denied: unknown or revoked Pollinator credential", http.StatusForbidden)
		return
	}
	if pollen != "" {
		decision := h.delegation.Authorize(core.DelegationRequest{
			Pollen:         pollen,
			OperationClass: core.CapGitPR,
			Substrate:      strings.TrimSpace(req.Substrate),
			Impact:         core.DelegationImpactHigh,
		})
		if !decision.Authorized {
			http.Error(w, "delegation denied: "+decision.Reason, http.StatusForbidden)
			return
		}
		// The authorized pollen travels onward in the context, never in the
		// request body: it selects the isolated workspace this operation runs
		// in, so a body-supplied pollen would let a caller claim another
		// subject's workspace.
		r = r.WithContext(core.WithPollen(r.Context(), pollen))
	}
	if strings.TrimSpace(req.Origin) == "" {
		req.Origin = session.OriginREST
	}

	result, err := h.core.GitPR(r.Context(), req)
	if err != nil {
		writeCoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *GitHandler) updatePullRequest(w http.ResponseWriter, r *http.Request) {
	var req core.GitPRUpdateInput
	if r.Body != nil && r.ContentLength != 0 {
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			http.Error(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
			return
		}
		var trailing any
		if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
	}
	if strings.TrimSpace(req.Substrate) == "" {
		http.Error(w, "substrate is required", http.StatusBadRequest)
		return
	}
	if h.delegation == nil {
		http.Error(w, "git.pr.update requires an authorized Pollinator", http.StatusForbidden)
		return
	}
	pollen, credentialOK := h.delegation.PollenFor(r)
	if !credentialOK {
		http.Error(w, "delegation denied: unknown or revoked Pollinator credential", http.StatusForbidden)
		return
	}
	if pollen != "" {
		decision := h.delegation.Authorize(core.DelegationRequest{
			Pollen:         pollen,
			OperationClass: core.CapGitPRUpdate,
			Substrate:      strings.TrimSpace(req.Substrate),
			Impact:         core.DelegationImpactHigh,
		})
		if !decision.Authorized {
			http.Error(w, "delegation denied: "+decision.Reason, http.StatusForbidden)
			return
		}
		r = r.WithContext(core.WithPollen(r.Context(), pollen))
	}
	if strings.TrimSpace(req.Origin) == "" {
		req.Origin = session.OriginREST
	}
	result, err := h.core.GitPRUpdate(r.Context(), req)
	if err != nil {
		writeCoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *GitHandler) branch(w http.ResponseWriter, r *http.Request) {
	var req core.GitBranchInput
	if r.Body != nil && r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
			return
		}
	}
	if strings.TrimSpace(req.Substrate) == "" || strings.TrimSpace(req.Branch) == "" {
		http.Error(w, "substrate and branch are required", http.StatusBadRequest)
		return
	}

	// A delegated invocation is authorized per-invocation against the active
	// grants; git.branch is its own operation-class, so a grant covering the
	// commit/push/pull-request loop does not confer it.
	pollen, credentialOK := h.delegation.PollenFor(r)
	if !credentialOK {
		http.Error(w, "delegation denied: unknown or revoked Pollinator credential", http.StatusForbidden)
		return
	}
	if pollen != "" {
		decision := h.delegation.Authorize(core.DelegationRequest{
			Pollen:         pollen,
			OperationClass: core.CapGitBranch,
			Substrate:      strings.TrimSpace(req.Substrate),
			Impact:         core.DelegationImpactMedium,
		})
		if !decision.Authorized {
			http.Error(w, "delegation denied: "+decision.Reason, http.StatusForbidden)
			return
		}
		// The authorized pollen travels onward in the context, never in the
		// request body: it selects the isolated workspace this operation runs
		// in, so a body-supplied pollen would let a caller claim another
		// subject's workspace.
		r = r.WithContext(core.WithPollen(r.Context(), pollen))
	}
	if strings.TrimSpace(req.Origin) == "" {
		req.Origin = session.OriginREST
	}

	result, err := h.core.GitBranch(r.Context(), req)
	if err != nil {
		writeCoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *GitHandler) status(w http.ResponseWriter, r *http.Request) {
	var req core.GitStatusInput
	if r.Body != nil && r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
			return
		}
	}
	if strings.TrimSpace(req.Substrate) == "" {
		http.Error(w, "substrate is required", http.StatusBadRequest)
		return
	}

	// Read-only does not mean ungated: a status response names branches and
	// changed file paths, which is repository content. The deny-closed default
	// applies to disclosure as much as to mutation, so git.status is its own
	// operation-class and is conferred by nothing else.
	pollen, credentialOK := h.delegation.PollenFor(r)
	if !credentialOK {
		http.Error(w, "delegation denied: unknown or revoked Pollinator credential", http.StatusForbidden)
		return
	}
	if pollen != "" {
		decision := h.delegation.Authorize(core.DelegationRequest{
			Pollen:         pollen,
			OperationClass: core.CapGitStatus,
			Substrate:      strings.TrimSpace(req.Substrate),
			Impact:         core.DelegationImpactLow,
		})
		if !decision.Authorized {
			http.Error(w, "delegation denied: "+decision.Reason, http.StatusForbidden)
			return
		}
		// The authorized pollen travels onward in the context, never in the
		// request body: it selects the isolated workspace this operation runs
		// in, so a body-supplied pollen would let a caller claim another
		// subject's workspace.
		r = r.WithContext(core.WithPollen(r.Context(), pollen))
	}
	if strings.TrimSpace(req.Origin) == "" {
		req.Origin = session.OriginREST
	}

	result, err := h.core.GitStatus(r.Context(), req)
	if err != nil {
		writeCoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *GitHandler) branchList(w http.ResponseWriter, r *http.Request) {
	var req core.GitBranchListInput
	if r.Body != nil && r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
			return
		}
	}
	if strings.TrimSpace(req.Substrate) == "" {
		http.Error(w, "substrate is required", http.StatusBadRequest)
		return
	}

	pollen, credentialOK := h.delegation.PollenFor(r)
	if !credentialOK {
		http.Error(w, "delegation denied: unknown or revoked Pollinator credential", http.StatusForbidden)
		return
	}
	if pollen != "" {
		decision := h.delegation.Authorize(core.DelegationRequest{
			Pollen:         pollen,
			OperationClass: core.CapGitBranchList,
			Substrate:      strings.TrimSpace(req.Substrate),
			Impact:         core.DelegationImpactLow,
		})
		if !decision.Authorized {
			http.Error(w, "delegation denied: "+decision.Reason, http.StatusForbidden)
			return
		}
		r = r.WithContext(core.WithPollen(r.Context(), pollen))
	}
	if strings.TrimSpace(req.Origin) == "" {
		req.Origin = session.OriginREST
	}

	result, err := h.core.GitBranchList(r.Context(), req)
	if err != nil {
		writeCoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *GitHandler) prune(w http.ResponseWriter, r *http.Request) {
	var req core.GitPruneInput
	if r.Body != nil && r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
			return
		}
	}
	if strings.TrimSpace(req.Substrate) == "" {
		http.Error(w, "substrate is required", http.StatusBadRequest)
		return
	}

	// git.prune is the ladder's only destructive operation and is its own
	// operation-class: no other grant confers it, notably not git.branch,
	// whose name would otherwise imply it.
	pollen, credentialOK := h.delegation.PollenFor(r)
	if !credentialOK {
		http.Error(w, "delegation denied: unknown or revoked Pollinator credential", http.StatusForbidden)
		return
	}
	if pollen != "" {
		decision := h.delegation.Authorize(core.DelegationRequest{
			Pollen:         pollen,
			OperationClass: core.CapGitPrune,
			Substrate:      strings.TrimSpace(req.Substrate),
			Impact:         core.DelegationImpactHigh,
		})
		if !decision.Authorized {
			http.Error(w, "delegation denied: "+decision.Reason, http.StatusForbidden)
			return
		}
		r = r.WithContext(core.WithPollen(r.Context(), pollen))
	}
	if strings.TrimSpace(req.Origin) == "" {
		req.Origin = session.OriginREST
	}

	result, err := h.core.GitPrune(r.Context(), req)
	if err != nil {
		writeCoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
