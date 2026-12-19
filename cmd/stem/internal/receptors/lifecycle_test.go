package receptors

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/opentendril/opentendril/cmd/stem/internal/core"
	"github.com/opentendril/opentendril/internal/release"
)

type lifecycleObserverStub struct {
	inventory core.LifecycleInventory
	err       error
	calls     int
}

func (s *lifecycleObserverStub) ObserveLifecycleInventory(context.Context) (core.LifecycleInventory, error) {
	s.calls++
	return s.inventory, s.err
}

func TestLifecycleHandlerReturnsCoreInventoryUnchanged(t *testing.T) {
	want := core.LifecycleInventory{
		Sources: []core.LifecycleSourceStatus{
			{Source: core.LifecycleSourceFruit, State: core.LifecycleSourceUnavailable, Reason: "history database unavailable"},
			{Source: core.LifecycleSourceRunWorkspace, State: core.LifecycleSourceAvailable, ItemCount: 1},
			{Source: core.LifecycleSourceDelegatedWorkspace, State: core.LifecycleSourceAvailable, ItemCount: 0},
		},
		RunWorkspaces: []core.RunWorkspaceReport{{
			AllocationRunID: "allocation-1",
			Repository:      "/repo/sample",
			Branch:          "sprout/task",
			Reason:          "RunWorkspace cleanliness is unknown; it is retained",
		}},
		DelegatedWorkspaces: []core.DelegatedWorkspaceReport{},
	}
	observer := &lifecycleObserverStub{inventory: want}
	rec := httptest.NewRecorder()
	NewLifecycleHandler(observer).Handle(rec, httptest.NewRequest(http.MethodGet, "/v1/lifecycle", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	if observer.calls != 1 {
		t.Fatalf("calls = %d, want 1", observer.calls)
	}
	var got core.LifecycleInventory
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("response = %+v, want %+v", got, want)
	}
	if !strings.Contains(rec.Body.String(), `"fruit":null`) || !strings.Contains(rec.Body.String(), `"delegatedWorkspaces":[]`) {
		t.Fatalf("body = %s, want null unavailable Fruit and an empty delegated list", rec.Body.String())
	}
}

func TestLifecycleHandlerReportsUnavailableObservation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
	}{
		{name: "not wired", err: errors.New("lifecycle inventory is not wired"), status: http.StatusServiceUnavailable},
		{name: "botanist only", err: core.ErrLifecycleInventoryBotanistOnly, status: http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			NewLifecycleHandler(&lifecycleObserverStub{err: tc.err}).Handle(rec, httptest.NewRequest(http.MethodGet, "/v1/lifecycle", nil))
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tc.status, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), "lifecycle inventory unavailable") {
				t.Fatalf("body = %q", rec.Body.String())
			}
		})
	}
}

func TestLifecycleHandlerRejectsNonGet(t *testing.T) {
	observer := &lifecycleObserverStub{}
	rec := httptest.NewRecorder()
	NewLifecycleHandler(observer).Handle(rec, httptest.NewRequest(http.MethodPost, "/v1/lifecycle", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
	if observer.calls != 0 {
		t.Fatalf("POST invoked Core %d times", observer.calls)
	}
}

func TestLifecycleHandlerNilObserverIsUnavailable(t *testing.T) {
	rec := httptest.NewRecorder()
	NewLifecycleHandler(nil).Handle(rec, httptest.NewRequest(http.MethodGet, "/v1/lifecycle", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
}

type releaseObservationStub struct{ observation release.Observation }

func (s releaseObservationStub) Snapshot() release.Observation { return s.observation }

func TestLifecycleHandlerIncludesPrivateReleaseObservation(t *testing.T) {
	want := release.Observation{
		InstalledVersion:    "0.5.4",
		AvailableVersion:    "0.5.5",
		State:               "available",
		LastSuccessfulCheck: time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC),
	}
	rec := httptest.NewRecorder()
	NewLifecycleHandler(&lifecycleObserverStub{}).
		WithReleaseObserver(releaseObservationStub{observation: want}).
		Handle(rec, httptest.NewRequest(http.MethodGet, "/v1/lifecycle", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var response struct {
		Release release.Observation `json:"release"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Release.InstalledVersion != want.InstalledVersion || response.Release.AvailableVersion != want.AvailableVersion || response.Release.State != want.State {
		t.Fatalf("release observation = %+v, want %+v", response.Release, want)
	}
}

func TestLifecycleHandlerReportsAndControlsWorkAdmission(t *testing.T) {
	gate := core.NewWorkAdmission()
	handler := NewLifecycleHandler(&lifecycleObserverStub{}).WithWorkAdmission(gate)
	closeRequest := httptest.NewRequest(http.MethodPost, "/v1/lifecycle/work-admission", strings.NewReader(`{"action":"close","ownerToken":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`))
	closeResponse := httptest.NewRecorder()
	handler.HandleWorkAdmission(closeResponse, closeRequest)
	if closeResponse.Code != http.StatusOK {
		t.Fatalf("close status = %d, want 200 (%s)", closeResponse.Code, closeResponse.Body.String())
	}
	var closed core.WorkAdmissionSnapshot
	if err := json.Unmarshal(closeResponse.Body.Bytes(), &closed); err != nil {
		t.Fatalf("decode close response: %v", err)
	}
	if closed.State != "closed" || closed.ActiveWork != 0 {
		t.Fatalf("close response = %+v, want closed with no active work", closed)
	}
	if _, err := gate.CloseForUpgrade("second-owner"); !errors.Is(err, core.ErrWorkAdmissionAlreadyClosed) {
		t.Fatalf("second close = %v, want already-closed error", err)
	}

	wrongOwnerRequest := httptest.NewRequest(http.MethodPost, "/v1/lifecycle/work-admission", strings.NewReader(`{"action":"open","ownerToken":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}`))
	wrongOwnerResponse := httptest.NewRecorder()
	handler.HandleWorkAdmission(wrongOwnerResponse, wrongOwnerRequest)
	if wrongOwnerResponse.Code != http.StatusConflict {
		t.Fatalf("competing open status = %d, want 409 (%s)", wrongOwnerResponse.Code, wrongOwnerResponse.Body.String())
	}
	if got := gate.Snapshot(); got.State != "closed" {
		t.Fatalf("snapshot after competing open = %+v, want closed", got)
	}

	openRequest := httptest.NewRequest(http.MethodPost, "/v1/lifecycle/work-admission", strings.NewReader(`{"action":"open","ownerToken":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`))
	openResponse := httptest.NewRecorder()
	handler.HandleWorkAdmission(openResponse, openRequest)
	if openResponse.Code != http.StatusOK {
		t.Fatalf("open status = %d, want 200 (%s)", openResponse.Code, openResponse.Body.String())
	}
	if got := gate.Snapshot(); got.State != "open" || got.ActiveWork != 0 {
		t.Fatalf("snapshot after open = %+v, want open", got)
	}
}

func TestLifecycleHandlerWorkAdmissionRejectsInvalidActions(t *testing.T) {
	handler := NewLifecycleHandler(&lifecycleObserverStub{}).WithWorkAdmission(core.NewWorkAdmission())
	request := httptest.NewRequest(http.MethodPost, "/v1/lifecycle/work-admission", strings.NewReader(`{"action":"install","ownerToken":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`))
	response := httptest.NewRecorder()
	handler.HandleWorkAdmission(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (%s)", response.Code, response.Body.String())
	}
}

func TestLifecycleHandlerWorkAdmissionRequiresOwnerToken(t *testing.T) {
	handler := NewLifecycleHandler(&lifecycleObserverStub{}).WithWorkAdmission(core.NewWorkAdmission())
	request := httptest.NewRequest(http.MethodPost, "/v1/lifecycle/work-admission", strings.NewReader(`{"action":"close"}`))
	response := httptest.NewRecorder()
	handler.HandleWorkAdmission(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (%s)", response.Code, response.Body.String())
	}
}
