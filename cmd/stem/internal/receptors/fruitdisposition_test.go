package receptors

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/opentendril/opentendril/cmd/stem/internal/core"
)

type fruitDispositionServiceStub struct {
	got    core.FruitDispositionInput
	result core.FruitDispositionResult
	err    error
	calls  int
}

func (s *fruitDispositionServiceStub) RecordFruitDisposition(_ context.Context, input core.FruitDispositionInput) (core.FruitDispositionResult, error) {
	s.calls++
	s.got = input
	return s.result, s.err
}

func validTestFruitID() string {
	return core.DeriveFruitID(core.FruitClaimIdentity{
		ProducerKind:     "seed",
		ProducerIdentity: "seed-1",
		Repository:       "github.com/org/repo",
		Branch:           "review/one",
		Commit:           "abc123",
	})
}

func TestFruitDispositionHandlerRouteAndStrictValidation(t *testing.T) {
	fruitID := validTestFruitID()
	stub := &fruitDispositionServiceStub{
		result: core.FruitDispositionResult{
			Changed: true,
			Item:    core.FruitInventoryItem{FruitID: fruitID, ReviewState: core.FruitReviewOutstanding, Disposition: core.FruitDispositionArchive, Visibility: core.FruitVisibilityArchived},
			Event:   core.FruitDisposition{EventID: 1, FruitID: fruitID, Disposition: core.FruitDispositionArchive, Visibility: core.FruitVisibilityArchived},
		},
	}
	handler := NewFruitDispositionHandler(stub)
	routes := handler.Routes()
	if len(routes) != 1 || routes[0].Pattern != "POST /v1/lifecycle/fruit/{fruitId}/disposition" {
		t.Fatalf("routes = %+v, want single POST disposition route", routes)
	}
	mux := http.NewServeMux()
	mux.HandleFunc(routes[0].Pattern, routes[0].Handler)

	body := `{"disposition":"archive","confirm":true,"acknowledgeGitStateUnverified":false,"expected":{"producerKind":"seed","producerIdentity":"seed-1","repository":"github.com/org/repo","branch":"review/one","commit":"abc123","reviewState":"outstanding","disposition":"unreviewed","visibility":"active","lastEventId":0}}`
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/lifecycle/fruit/"+fruitID+"/disposition", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	if stub.calls != 1 || stub.got.FruitID != fruitID || stub.got.Disposition != core.FruitDispositionArchive || !stub.got.Confirm {
		t.Fatalf("forwarded input = %+v calls=%d", stub.got, stub.calls)
	}
	var got core.FruitDispositionResult
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !got.Changed || got.Event.EventID != 1 {
		t.Fatalf("result = %+v", got)
	}

	// Reject unknown fields (e.g. actor spoofing), missing confirm, missing expected, and non-exact fruitId.
	badCases := []struct {
		name string
		path string
		body string
	}{
		{"invalid id", "/v1/lifecycle/fruit/fruit-BAD/disposition", body},
		{"unknown field", "/v1/lifecycle/fruit/" + fruitID + "/disposition", `{"actor":"spoof","disposition":"archive","confirm":true,"expected":{"producerKind":"seed"}}`},
		{"missing confirm", "/v1/lifecycle/fruit/" + fruitID + "/disposition", `{"disposition":"archive","confirm":false,"expected":{"producerKind":"seed"}}`},
		{"missing expected", "/v1/lifecycle/fruit/" + fruitID + "/disposition", `{"disposition":"archive","confirm":true}`},
		{"empty body", "/v1/lifecycle/fruit/" + fruitID + "/disposition", ``},
		{"trailing json", "/v1/lifecycle/fruit/" + fruitID + "/disposition", body + `{}`},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body)))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400 (%s)", rec.Code, rec.Body.String())
			}
		})
	}
	if stub.calls != 1 {
		t.Fatalf("invalid requests reached Core; calls = %d, want 1", stub.calls)
	}
}

func TestFruitDispositionHandlerErrorMapping(t *testing.T) {
	fruitID := validTestFruitID()
	body := `{"disposition":"archive","confirm":true,"expected":{"producerKind":"seed","producerIdentity":"seed-1","repository":"github.com/org/repo","branch":"review/one","commit":"abc123","reviewState":"outstanding","disposition":"unreviewed","visibility":"active","lastEventId":0}}`
	cases := []struct {
		err  error
		want int
	}{
		{core.ErrFruitDispositionBotanistOnly, http.StatusForbidden},
		{core.ErrFruitInvalidIdentity, http.StatusBadRequest},
		{core.ErrFruitInvalidDisposition, http.StatusBadRequest},
		{core.ErrFruitConfirmationRequired, http.StatusBadRequest},
		{core.ErrFruitUnknownAckRequired, http.StatusBadRequest},
		{core.ErrFruitNotFound, http.StatusNotFound},
		{core.ErrFruitConfirmationStale, http.StatusConflict},
		{core.ErrFruitDispositionConflict, http.StatusConflict},
		{core.ErrWorkAdmissionActive, http.StatusConflict},
		{core.ErrWorkAdmissionClosed, http.StatusServiceUnavailable},
		{core.ErrFruitInventoryNotWired, http.StatusServiceUnavailable},
		{core.ErrFruitDispositionNotWired, http.StatusServiceUnavailable},
		{errors.New("disk error"), http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.err.Error(), func(t *testing.T) {
			mux := http.NewServeMux()
			handler := NewFruitDispositionHandler(&fruitDispositionServiceStub{err: tc.err})
			mux.HandleFunc(handler.Routes()[0].Pattern, handler.Routes()[0].Handler)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/lifecycle/fruit/"+fruitID+"/disposition", strings.NewReader(body)))
			if rec.Code != tc.want {
				t.Fatalf("err=%v status=%d, want %d (%s)", tc.err, rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}
