package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/opentendril/opentendril/cmd/stem/internal/core"
	"github.com/opentendril/opentendril/cmd/stem/internal/receptors"
)

func TestDefaultPublicIngressLimits(t *testing.T) {
	limits := defaultPublicIngressLimits()
	if limits.maxTCPConnections != 128 {
		t.Errorf("maxTCPConnections = %d, want 128", limits.maxTCPConnections)
	}
	if limits.readHeaderTimeout != 5*time.Second {
		t.Errorf("readHeaderTimeout = %s, want 5s", limits.readHeaderTimeout)
	}
	if limits.idleTimeout != 60*time.Second {
		t.Errorf("idleTimeout = %s, want 60s", limits.idleTimeout)
	}
	if limits.maxHeaderBytes != 32<<10 {
		t.Errorf("maxHeaderBytes = %d, want 32 KiB", limits.maxHeaderBytes)
	}
	if limits.ordinaryBodyBytes != 4<<20 {
		t.Errorf("ordinaryBodyBytes = %d, want 4 MiB", limits.ordinaryBodyBytes)
	}
	if limits.gitApplyMCPBodyBytes != receptors.MaxGitApplyRequestBodyBytes {
		t.Errorf("gitApplyMCPBodyBytes = %d, want %d", limits.gitApplyMCPBodyBytes, receptors.MaxGitApplyRequestBodyBytes)
	}
	if limits.mintBodyBytes != 16<<10 {
		t.Errorf("mintBodyBytes = %d, want 16 KiB", limits.mintBodyBytes)
	}
	if limits.maxRequests != 64 {
		t.Errorf("maxRequests = %d, want 64", limits.maxRequests)
	}
	if limits.maxAuthenticatedAdmissions != 32 {
		t.Errorf("maxAuthenticatedAdmissions = %d, want 32", limits.maxAuthenticatedAdmissions)
	}
	if limits.maxObservations != 16 {
		t.Errorf("maxObservations = %d, want 16", limits.maxObservations)
	}
	if limits.maxMintRequests != 8 {
		t.Errorf("maxMintRequests = %d, want 8", limits.maxMintRequests)
	}
	if limits.mintRatePerSecond != 4 {
		t.Errorf("mintRatePerSecond = %v, want 4", limits.mintRatePerSecond)
	}
	if limits.mintBurst != 8 {
		t.Errorf("mintBurst = %d, want 8", limits.mintBurst)
	}
}

func TestPublicIngressOuterBodyLimitIsExpandedOnlyForMCPPost(t *testing.T) {
	limits := defaultPublicIngressLimits()
	if limits.gitApplyMCPBodyBytes <= limits.ordinaryBodyBytes {
		t.Fatalf("gitApplyMCPBodyBytes = %d, must exceed ordinary 4 MiB bound %d", limits.gitApplyMCPBodyBytes, limits.ordinaryBodyBytes)
	}
	ingress := newPublicIngress(limits, nil)
	var handled atomic.Int32
	handler := ingress.wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			http.Error(w, "bounded body read failed", http.StatusRequestEntityTooLarge)
			return
		}
		handled.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	largeButAllowed := strings.Repeat("x", int(limits.ordinaryBodyBytes)+1)
	for _, test := range []struct {
		name   string
		method string
		path   string
		body   string
		status int
	}{
		{name: "ordinary route retains 4 MiB bound", method: http.MethodPost, path: "/v1/seeds/grow", body: largeButAllowed, status: http.StatusRequestEntityTooLarge},
		{name: "removed git.apply path retains ordinary bound", method: http.MethodPost, path: "/v1/git/apply", body: largeButAllowed, status: http.StatusRequestEntityTooLarge},
		{name: "ordinary git status route retains 4 MiB bound", method: http.MethodPost, path: "/v1/git/status", body: largeButAllowed, status: http.StatusRequestEntityTooLarge},
		{name: "MCP path with wrong method retains ordinary bound", method: http.MethodPut, path: publicMCPPath, body: largeButAllowed, status: http.StatusRequestEntityTooLarge},
		{name: "MCP POST receives larger bounded outer ceiling", method: http.MethodPost, path: publicMCPPath, body: largeButAllowed, status: http.StatusNoContent},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, test.path, strings.NewReader(test.body))
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.status {
				t.Fatalf("status = %d, want %d", response.Code, test.status)
			}
		})
	}
	if handled.Load() != 1 {
		t.Fatalf("downstream handler received %d requests, want only the bounded MCP POST request", handled.Load())
	}
}

func TestPublicIngressRejectsOversizedMCPOuterTransportBody(t *testing.T) {
	ingress := newPublicIngress(defaultPublicIngressLimits(), nil)
	var handled atomic.Int32
	handler := ingress.wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}
		handled.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	body := strings.Repeat("x", receptors.MaxGitApplyRequestBodyBytes+1)
	for _, chunked := range []bool{false, true} {
		name := "known-length"
		if chunked {
			name = "chunked"
		}
		t.Run(name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, publicMCPPath, strings.NewReader(body))
			if chunked {
				request.ContentLength = -1
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusRequestEntityTooLarge {
				t.Fatalf("oversized MCP outer transport status = %d, want 413", response.Code)
			}
		})
	}
	if handled.Load() != 0 {
		t.Fatal("oversized MCP outer transport body completed downstream")
	}
}

func TestIsAllowedExpandedGitApplyMCPEnvelope(t *testing.T) {
	writeTemp := func(t *testing.T, data []byte) *os.File {
		t.Helper()
		file, err := os.CreateTemp(t.TempDir(), "envelope-*")
		if err != nil {
			t.Fatalf("create temp file: %v", err)
		}
		t.Cleanup(func() { _ = file.Close() })
		if _, err := file.Write(data); err != nil {
			t.Fatalf("write temp file: %v", err)
		}
		return file
	}

	splitPadding := func(prefixLen int, runeBytes string) []byte {
		padLen := (32 << 10) - prefixLen
		if padLen < 0 {
			t.Fatalf("prefix too long: %d", prefixLen)
		}
		return []byte(`{"method":"tools/call","params":{"name":"gitApply","arguments":{"substrate":"demo","patch":"` + strings.Repeat("a", padLen) + runeBytes + `"}}}`)
	}

	deepObject := strings.Repeat(`{"a":`, maxExpandedMCPJSONDepth) + `1` + strings.Repeat(`}`, maxExpandedMCPJSONDepth)
	var keyFlood strings.Builder
	keyFlood.WriteString(`{"method":"tools/call","params":{"name":"gitApply","arguments":{`)
	for i := 0; i <= maxExpandedMCPJSONKeys; i++ {
		if i > 0 {
			keyFlood.WriteByte(',')
		}
		keyFlood.WriteString(`"k`)
		keyFlood.WriteString(strings.Repeat("x", i/100))
		keyFlood.WriteString(string(rune('0' + (i % 10))))
		keyFlood.WriteString(string(rune('a' + ((i / 10) % 26))))
		keyFlood.WriteString(`":1`)
	}
	keyFlood.WriteString(`}}}`)

	prefixLen := len(`{"method":"tools/call","params":{"name":"gitApply","arguments":{"substrate":"demo","patch":"`)
	cases := []struct {
		name string
		data []byte
		want bool
	}{
		{name: "exact gitApply", data: []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"gitApply","arguments":{"substrate":"demo","expectedHead":"0123","patch":"diff"}}}`), want: true},
		{name: "exact git.apply", data: []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"git.apply","arguments":{"substrate":"demo","expectedHead":"0123","patch":"diff"}}}`), want: true},
		{name: "trailing whitespace allowed", data: []byte(`{"method":"tools/call","params":{"name":"gitApply","arguments":{}}}   ` + "\n\t"), want: true},
		{name: "split 2-byte UTF-8 rune across 32 KiB boundary", data: splitPadding(prefixLen+1, "\u00e9"), want: true},
		{name: "split 3-byte UTF-8 rune across 32 KiB boundary", data: splitPadding(prefixLen+1, "\u20ac"), want: true},
		{name: "split 4-byte UTF-8 rune across 32 KiB boundary", data: splitPadding(prefixLen+2, "\U0001f331"), want: true},
		{name: "literal valid U+FFFD allowed", data: []byte("{\"method\":\"tools/call\",\"params\":{\"name\":\"gitApply\",\"arguments\":{\"patch\":\"\xef\xbf\xbd\"}}}"), want: true},
		{name: "invalid UTF-8 byte rejected", data: []byte("{\"method\":\"tools/call\",\"params\":{\"name\":\"gitApply\",\"arguments\":{\"patch\":\"\xff\"}}}"), want: false},
		{name: "truncated UTF-8 at EOF rejected", data: []byte{0x7b, 0xe2, 0x82}, want: false},
		{name: "duplicate root method key", data: []byte(`{"method":"tools/call","method":"tools/call","params":{"name":"gitApply"}}`), want: false},
		{name: "duplicate root method different value", data: []byte(`{"method":"tools/call","method":"tools/list","params":{"name":"gitApply"}}`), want: false},
		{name: "duplicate params name key", data: []byte(`{"method":"tools/call","params":{"name":"gitApply","name":"sproutGrow"}}`), want: false},
		{name: "duplicate nested arguments key", data: []byte(`{"method":"tools/call","params":{"name":"gitApply","arguments":{"substrate":"demo","substrate":"other"}}}`), want: false},
		{name: "case-folded method key", data: []byte(`{"Method":"tools/call","params":{"name":"gitApply"}}`), want: false},
		{name: "case-folded params key", data: []byte(`{"method":"tools/call","Params":{"name":"gitApply"}}`), want: false},
		{name: "case-folded name key", data: []byte(`{"method":"tools/call","params":{"Name":"gitApply"}}`), want: false},
		{name: "case-folded tool gitapply", data: []byte(`{"method":"tools/call","params":{"name":"gitapply"}}`), want: false},
		{name: "case-folded tool GitApply", data: []byte(`{"method":"tools/call","params":{"name":"GitApply"}}`), want: false},
		{name: "case-folded tool GIT.APPLY", data: []byte(`{"method":"tools/call","params":{"name":"GIT.APPLY"}}`), want: false},
		{name: "other tool name", data: []byte(`{"method":"tools/call","params":{"name":"sproutGrow"}}`), want: false},
		{name: "missing method", data: []byte(`{"params":{"name":"gitApply"}}`), want: false},
		{name: "non-string method", data: []byte(`{"method":["tools/call"],"params":{"name":"gitApply"}}`), want: false},
		{name: "non-object params", data: []byte(`{"method":"tools/call","params":"gitApply"}`), want: false},
		{name: "missing name", data: []byte(`{"method":"tools/call","params":{"arguments":{}}}`), want: false},
		{name: "non-string name", data: []byte(`{"method":"tools/call","params":{"name":{"gitApply":true}}}`), want: false},
		{name: "trailing JSON object", data: []byte(`{"method":"tools/call","params":{"name":"gitApply"}}{}`), want: false},
		{name: "deep nesting beyond limit", data: []byte(`{"method":"tools/call","params":{"name":"gitApply","arguments":` + deepObject + `}}`), want: false},
		{name: "key flood beyond limit", data: []byte(keyFlood.String()), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			file := writeTemp(t, tc.data)
			if got := isAllowedExpandedGitApplyMCPEnvelope(file); got != tc.want {
				t.Fatalf("isAllowedExpandedGitApplyMCPEnvelope = %v, want %v", got, tc.want)
			}
			if tc.want {
				offset, err := file.Seek(0, io.SeekCurrent)
				if err != nil || offset != 0 {
					t.Fatalf("file offset after allowed check = %d, err=%v; want 0", offset, err)
				}
			}
		})
	}
}

func TestPublicIngressExpandedMCPAuthCapacityAndTempCleanup(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("TMPDIR", tempDir)

	fixture := newRemoteMuxTestFixture(t, "", nil)
	signer := fixture.signer
	token, err := signer.MintAccessToken("claude", time.Minute, core.AccessTokenScope{})
	if err != nil {
		t.Fatalf("mint access token: %v", err)
	}
	limits := defaultPublicIngressLimits()
	limits.maxRequests = 4
	limits.maxAuthenticatedAdmissions = 1
	ingress := newPublicIngress(limits, nil)
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1", ingress.authenticate(signer, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Hold") == "1" {
			entered <- struct{}{}
			<-release
		}
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			http.Error(w, "read failed", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	handler := ingress.wrap(mux)
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()

	assertNoTempFiles := func(t *testing.T) {
		t.Helper()
		entries, readErr := os.ReadDir(tempDir)
		if readErr != nil {
			t.Fatalf("read TMPDIR: %v", readErr)
		}
		if len(entries) != 0 {
			t.Fatalf("leaked %d temporary file(s) in TMPDIR", len(entries))
		}
	}

	smallBody := `{"method":"tools/call","params":{"name":"sproutGrow","arguments":{}}}`
	expandedValid := `{"method":"tools/call","params":{"name":"gitApply","arguments":{"pad":"` + strings.Repeat("a", int(limits.ordinaryBodyBytes)) + `"}}}`
	expandedDenied := `{"method":"tools/call","params":{"name":"sproutGrow","arguments":{"pad":"` + strings.Repeat("a", int(limits.ordinaryBodyBytes)) + `"}}}`

	// Unauthenticated requests at < 4 MiB and in (4 MiB, MaxGitApplyRequestBodyBytes] must read 0 bytes and create 0 temp files.
	for _, tc := range []struct {
		name   string
		bearer string
		body   string
	}{
		{name: "missing bearer small", bearer: "", body: smallBody},
		{name: "forged token expanded", bearer: "Bearer forged-access-token", body: expandedValid},
		{name: "durable root expanded", bearer: "Bearer " + fixture.root, body: expandedValid},
		{name: "botanist key expanded", bearer: "Bearer botanist-key", body: expandedValid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := newPublicIngressTestBody(tc.body)
			req := httptest.NewRequest(http.MethodPost, publicMCPPath, body)
			req.ContentLength = int64(len(tc.body))
			if tc.bearer != "" {
				req.Header.Set("Authorization", tc.bearer)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", rec.Code)
			}
			if body.reads.Load() != 0 {
				t.Fatalf("unauthenticated request read body %d time(s)", body.reads.Load())
			}
			assertNoTempFiles(t)
		})
	}

	// Unauthenticated known-length > MaxGitApplyRequestBodyBytes returns 413 with 0 body reads.
	overBody := newPublicIngressTestBody(strings.Repeat("x", receptors.MaxGitApplyRequestBodyBytes+1))
	overReq := httptest.NewRequest(http.MethodPost, publicMCPPath, overBody)
	overReq.ContentLength = int64(receptors.MaxGitApplyRequestBodyBytes + 1)
	overRec := httptest.NewRecorder()
	handler.ServeHTTP(overRec, overReq)
	if overRec.Code != http.StatusRequestEntityTooLarge || overBody.reads.Load() != 0 {
		t.Fatalf("unauthenticated > max known-length status/reads = %d/%d, want 413/0", overRec.Code, overBody.reads.Load())
	}
	assertNoTempFiles(t)

	// Hold the single authenticated admission slot and assert 503 with 0 body reads and 0 temp files.
	holdReq := httptest.NewRequest(http.MethodPost, publicMCPPath, strings.NewReader(smallBody))
	holdReq.Header.Set("Authorization", "Bearer "+token)
	holdReq.Header.Set("X-Hold", "1")
	holdDone := make(chan struct{})
	go func() {
		handler.ServeHTTP(httptest.NewRecorder(), holdReq)
		close(holdDone)
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("hold request did not acquire admission")
	}
	for _, tc := range []struct {
		name string
		body string
	}{
		{name: "full admission small", body: smallBody},
		{name: "full admission expanded", body: expandedValid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := newPublicIngressTestBody(tc.body)
			req := httptest.NewRequest(http.MethodPost, publicMCPPath, body)
			req.ContentLength = int64(len(tc.body))
			req.Header.Set("Authorization", "Bearer "+token)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusServiceUnavailable {
				t.Fatalf("status = %d, want 503", rec.Code)
			}
			if body.reads.Load() != 0 {
				t.Fatalf("capacity rejection read body %d time(s)", body.reads.Load())
			}
			assertNoTempFiles(t)
		})
	}
	close(release)
	<-holdDone

	// Chunked accepted and rejected requests in (4 MiB, MaxGitApplyRequestBodyBytes] must clean up temp files.
	for _, tc := range []struct {
		name   string
		body   string
		status int
	}{
		{name: "chunked accepted expanded gitApply", body: expandedValid, status: http.StatusNoContent},
		{name: "chunked rejected expanded sproutGrow", body: expandedDenied, status: http.StatusRequestEntityTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, publicMCPPath, bytes.NewReader([]byte(tc.body)))
			req.ContentLength = -1
			req.Header.Set("Authorization", "Bearer "+token)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d", rec.Code, tc.status)
			}
			assertNoTempFiles(t)
		})
	}
}

func TestPublicRequestConcurrencyRejectsPromptlyAndReleases(t *testing.T) {
	limits := defaultPublicIngressLimits()
	limits.maxRequests = 2
	ingress := newPublicIngress(limits, nil)
	entered := make(chan struct{}, 3)
	release := make(chan struct{})
	finished := make(chan struct{}, 3)
	handler := ingress.wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		entered <- struct{}{}
		<-release
		w.WriteHeader(http.StatusNoContent)
		finished <- struct{}{}
	}))
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()

	start := func() *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		go handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/health", nil))
		return recorder
	}
	first := start()
	second := start()
	for range 2 {
		select {
		case <-entered:
		case <-time.After(time.Second):
			t.Fatal("request did not enter the bounded handler")
		}
	}

	third := httptest.NewRecorder()
	thirdDone := make(chan struct{})
	go func() {
		handler.ServeHTTP(third, httptest.NewRequest(http.MethodGet, "/health", nil))
		close(thirdDone)
	}()
	select {
	case <-thirdDone:
	case <-time.After(time.Second):
		t.Fatal("exhausted public request slot waited instead of failing promptly")
	}
	if third.Code != http.StatusServiceUnavailable {
		t.Fatalf("exhausted request status = %d, want 503", third.Code)
	}

	close(release)
	for range 2 {
		select {
		case <-finished:
		case <-time.After(time.Second):
			t.Fatal("active request did not finish after release")
		}
	}
	for _, response := range []*httptest.ResponseRecorder{first, second} {
		if response.Code != http.StatusNoContent {
			t.Errorf("released request status = %d, want 204", response.Code)
		}
	}

	fourth := httptest.NewRecorder()
	handler.ServeHTTP(fourth, httptest.NewRequest(http.MethodGet, "/health", nil))
	if fourth.Code != http.StatusNoContent {
		t.Fatalf("request after capacity release status = %d, want 204", fourth.Code)
	}
}

func TestPublicAuthenticatedAdmissionFollowsAuthenticationAndPrecedesBodyRead(t *testing.T) {
	signer, token := newPublicIngressTestAccessToken(t)
	limits := defaultPublicIngressLimits()
	limits.maxRequests = 4
	limits.maxAuthenticatedAdmissions = 1
	ingress := newPublicIngress(limits, nil)
	var accessTokenVerified atomic.Bool
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	var coreCalls atomic.Int32
	mux := http.NewServeMux()
	verifier := publicIngressObservedVerifier{AccessTokenVerifier: signer, verified: &accessTokenVerified}
	mux.HandleFunc("POST /v1", ingress.authenticate(verifier, func(w http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		<-release
		if _, err := io.ReadAll(r.Body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		coreCalls.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	handler := ingress.wrap(mux)
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()

	firstBody := newPublicIngressTestBody("first body")
	firstBody.authenticated = &accessTokenVerified
	first := httptest.NewRecorder()
	firstRequest := httptest.NewRequest(http.MethodPost, "/v1", firstBody)
	firstRequest.Header.Set("Authorization", "Bearer "+token)
	firstDone := make(chan struct{})
	go func() {
		handler.ServeHTTP(first, firstRequest)
		close(firstDone)
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("valid access token did not enter the governed handler")
	}

	invalidBody := newPublicIngressTestBody("invalid token body")
	invalidRequest := httptest.NewRequest(http.MethodPost, "/v1", invalidBody)
	invalidRequest.Header.Set("Authorization", "Bearer forged-access-token")
	invalid := httptest.NewRecorder()
	handler.ServeHTTP(invalid, invalidRequest)
	if invalid.Code != http.StatusUnauthorized {
		t.Fatalf("failed authentication status = %d, want 401", invalid.Code)
	}
	if got := invalidBody.reads.Load(); got != 0 {
		t.Fatalf("failed authentication consumed the body: %d reads", got)
	}

	fullBody := newPublicIngressTestBody("valid but capacity is full")
	fullRequest := httptest.NewRequest(http.MethodPost, "/v1", fullBody)
	fullRequest.Header.Set("Authorization", "Bearer "+token)
	full := httptest.NewRecorder()
	handler.ServeHTTP(full, fullRequest)
	if full.Code != http.StatusServiceUnavailable {
		t.Fatalf("full governed admission status = %d, want 503", full.Code)
	}
	if got := fullBody.reads.Load(); got != 0 {
		t.Fatalf("capacity rejection consumed the body: %d reads", got)
	}
	if got := coreCalls.Load(); got != 0 {
		t.Fatalf("Core-equivalent handler calls before active request release = %d, want 0", got)
	}

	close(release)
	select {
	case <-firstDone:
	case <-time.After(time.Second):
		t.Fatal("valid request did not finish after release")
	}
	if first.Code != http.StatusNoContent || coreCalls.Load() != 1 {
		t.Fatalf("released valid request status/calls = %d/%d, want 204/1", first.Code, coreCalls.Load())
	}
	if firstBody.reads.Load() == 0 {
		t.Fatal("valid authenticated request never reached body decoding")
	}
	if firstBody.readBeforeAuthentication.Load() {
		t.Fatal("valid authenticated request body was read before access-token authentication succeeded")
	}
}

func TestPublicObservationConcurrencyIsAdditionalAndReleases(t *testing.T) {
	signer, token := newPublicIngressTestAccessToken(t)
	limits := defaultPublicIngressLimits()
	limits.maxRequests = 4
	limits.maxAuthenticatedAdmissions = 2
	limits.maxObservations = 1
	ingress := newPublicIngress(limits, nil)
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	var observations atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/phytomers/{sessionId}/watch", ingress.authenticate(signer, func(w http.ResponseWriter, _ *http.Request) {
		observations.Add(1)
		entered <- struct{}{}
		<-release
		w.WriteHeader(http.StatusNoContent)
	}))
	handler := ingress.wrap(mux)
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()

	start := func(sessionID string) (*httptest.ResponseRecorder, <-chan struct{}) {
		request := httptest.NewRequest(http.MethodGet, "/v1/phytomers/"+sessionID+"/watch", nil)
		request.Header.Set("Authorization", "Bearer "+token)
		recorder := httptest.NewRecorder()
		done := make(chan struct{})
		go func() {
			handler.ServeHTTP(recorder, request)
			close(done)
		}()
		return recorder, done
	}
	first, firstDone := start("session-1")
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("first authenticated observation did not enter")
	}

	second, secondDone := start("session-2")
	select {
	case <-secondDone:
	case <-time.After(time.Second):
		t.Fatal("observation cap rejection did not return promptly")
	}
	if second.Code != http.StatusServiceUnavailable {
		t.Fatalf("observation cap status = %d, want 503", second.Code)
	}
	if observations.Load() != 1 {
		t.Fatalf("observation handler entries = %d, want 1", observations.Load())
	}

	invalid := httptest.NewRecorder()
	invalidRequest := httptest.NewRequest(http.MethodGet, "/v1/phytomers/session-2/watch", nil)
	invalidRequest.Header.Set("Authorization", "Bearer forged-access-token")
	handler.ServeHTTP(invalid, invalidRequest)
	if invalid.Code != http.StatusUnauthorized || observations.Load() != 1 {
		t.Fatalf("invalid observation reached watch handler: status/entries = %d/%d", invalid.Code, observations.Load())
	}

	close(release)
	select {
	case <-firstDone:
	case <-time.After(time.Second):
		t.Fatal("first observation did not finish after release")
	}
	if first.Code != http.StatusNoContent {
		t.Fatalf("first observation status = %d, want 204", first.Code)
	}
	third, thirdDone := start("session-3")
	select {
	case <-thirdDone:
	case <-time.After(time.Second):
		t.Fatal("observation after capacity release did not finish")
	}
	if third.Code != http.StatusNoContent || observations.Load() != 2 {
		t.Fatalf("observation after release status/entries = %d/%d, want 204/2", third.Code, observations.Load())
	}
}

func TestPublicMintConcurrencyAndRateAreBounded(t *testing.T) {
	limits := defaultPublicIngressLimits()
	limits.maxRequests = 4
	limits.maxMintRequests = 1
	limits.mintBurst = 20
	limits.mintRatePerSecond = 20
	ingress := newPublicIngress(limits, nil)
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/pollinator/token", func(w http.ResponseWriter, _ *http.Request) {
		entered <- struct{}{}
		<-release
		w.WriteHeader(http.StatusNoContent)
	})
	handler := ingress.wrap(mux)
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()

	start := func() (*httptest.ResponseRecorder, <-chan struct{}) {
		recorder := httptest.NewRecorder()
		done := make(chan struct{})
		go func() {
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/v1/pollinator/token", nil))
			close(done)
		}()
		return recorder, done
	}
	first, firstDone := start()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("first mint request did not enter")
	}
	second, secondDone := start()
	select {
	case <-secondDone:
	case <-time.After(time.Second):
		t.Fatal("exhausted mint concurrency waited instead of failing")
	}
	if second.Code != http.StatusServiceUnavailable {
		t.Fatalf("exhausted mint concurrency status = %d, want 503", second.Code)
	}
	close(release)
	select {
	case <-firstDone:
	case <-time.After(time.Second):
		t.Fatal("mint handler did not finish after release")
	}
	if first.Code != http.StatusNoContent {
		t.Fatalf("first mint status = %d, want 204", first.Code)
	}

	current := time.Unix(100, 0)
	rateLimits := defaultPublicIngressLimits()
	rateLimits.maxRequests = 4
	rateLimits.maxMintRequests = 2
	rateLimits.mintRatePerSecond = 1
	rateLimits.mintBurst = 1
	rateIngress := newPublicIngress(rateLimits, func() time.Time { return current })
	rateMux := http.NewServeMux()
	rateCalls := atomic.Int32{}
	rateMux.HandleFunc("POST /v1/pollinator/token", func(w http.ResponseWriter, _ *http.Request) {
		rateCalls.Add(1)
		w.WriteHeader(http.StatusNoContent)
	})
	rateHandler := rateIngress.wrap(rateMux)
	request := func(headers map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/v1/pollinator/token", nil)
		for name, value := range headers {
			req.Header.Set(name, value)
		}
		rec := httptest.NewRecorder()
		rateHandler.ServeHTTP(rec, req)
		return rec
	}
	if got := request(map[string]string{"X-Forwarded-For": "192.0.2.1"}).Code; got != http.StatusNoContent {
		t.Fatalf("initial burst request status = %d, want 204", got)
	}
	if got := request(map[string]string{
		"Forwarded":         "for=127.0.0.1;host=localhost;proto=http",
		"X-Forwarded-For":   "127.0.0.1",
		"X-Forwarded-Host":  "localhost",
		"X-Forwarded-Proto": "http",
	}).Code; got != http.StatusTooManyRequests {
		t.Fatalf("forwarded-header mint pressure status = %d, want 429", got)
	}
	if rateCalls.Load() != 1 {
		t.Fatalf("rate-limited handler calls = %d, want 1", rateCalls.Load())
	}
	current = current.Add(time.Second)
	if got := request(map[string]string{"X-Forwarded-For": "203.0.113.77"}).Code; got != http.StatusNoContent {
		t.Fatalf("refilled global rate request status = %d, want 204", got)
	}
	if rateCalls.Load() != 2 {
		t.Fatalf("refilled mint handler calls = %d, want 2", rateCalls.Load())
	}
}

func TestPublicMintRateBurstAndRefillAreDeterministic(t *testing.T) {
	limits := defaultPublicIngressLimits()
	current := time.Unix(200, 0)
	ingress := newPublicIngress(limits, func() time.Time { return current })
	for i := 0; i < 8; i++ {
		if !ingress.mintRate.allow() {
			t.Fatalf("initial burst request %d was refused", i+1)
		}
	}
	if ingress.mintRate.allow() {
		t.Fatal("request beyond the configured initial burst was allowed")
	}
	current = current.Add(250 * time.Millisecond)
	if !ingress.mintRate.allow() {
		t.Fatal("one request did not refill after 250ms at 4 requests/second")
	}
	if ingress.mintRate.allow() {
		t.Fatal("rate limiter allowed more than one refilled request")
	}
}

func TestPublicBodyLimitsRejectOversizeAndAllowConfiguredBoundary(t *testing.T) {
	limits := defaultPublicIngressLimits()
	limits.ordinaryBodyBytes = 4
	limits.gitApplyMCPBodyBytes = limits.ordinaryBodyBytes
	limits.mintBodyBytes = 3
	ingress := newPublicIngress(limits, nil)
	var ordinaryCalls, mintCalls atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1", func(w http.ResponseWriter, r *http.Request) {
		ordinaryCalls.Add(1)
		if _, err := io.ReadAll(r.Body); err != nil {
			http.Error(w, "bounded body", http.StatusRequestEntityTooLarge)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /v1/pollinator/token", func(w http.ResponseWriter, r *http.Request) {
		mintCalls.Add(1)
		if _, err := io.ReadAll(r.Body); err != nil {
			http.Error(w, "bounded mint body", http.StatusRequestEntityTooLarge)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	handler := ingress.wrap(mux)
	request := func(path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	if got := request("/v1", "1234").Code; got != http.StatusNoContent {
		t.Fatalf("ordinary body at limit status = %d, want 204", got)
	}
	if got := request("/v1", "12345").Code; got != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized ordinary body status = %d, want 413", got)
	}
	if got := ordinaryCalls.Load(); got != 1 {
		t.Fatalf("ordinary handler calls = %d, want 1", got)
	}
	if got := request("/v1/pollinator/token", "123").Code; got != http.StatusNoContent {
		t.Fatalf("mint body at limit status = %d, want 204", got)
	}
	if got := request("/v1/pollinator/token", "1234").Code; got != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized mint body status = %d, want 413", got)
	}
	if got := mintCalls.Load(); got != 1 {
		t.Fatalf("mint handler calls = %d, want 1", got)
	}
}

func TestPublicChunkedBodyLimitUsesBoundedReader(t *testing.T) {
	limits := defaultPublicIngressLimits()
	limits.ordinaryBodyBytes = 4
	limits.gitApplyMCPBodyBytes = limits.ordinaryBodyBytes
	ingress := newPublicIngress(limits, nil)
	var coreCalls atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1", func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.ReadAll(r.Body); err != nil {
			if _, ok := err.(*http.MaxBytesError); ok {
				http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
				return
			}
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		coreCalls.Add(1)
		w.WriteHeader(http.StatusNoContent)
	})
	handler := ingress.wrap(mux)
	request := httptest.NewRequest(http.MethodPost, "/v1", strings.NewReader("12345"))
	request.ContentLength = -1
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("chunked oversized body status = %d, want 413", response.Code)
	}
	if coreCalls.Load() != 0 {
		t.Fatalf("Core-equivalent handler calls = %d, want 0", coreCalls.Load())
	}
}

func TestRemoteIngressResourceRejectionsDoNotChangeMintAuthentication(t *testing.T) {
	fixture := newRemoteMuxTestFixture(t, "", nil)
	limits := defaultPublicIngressLimits()
	limits.maxRequests = 8
	limits.maxMintRequests = 8
	limits.mintBurst = 2
	limits.mintRatePerSecond = 1
	current := time.Unix(300, 0)
	handler := buildRemoteServeHandlerWithLimits(fixture.deps, limits, func() time.Time { return current })
	request := func(bearer string, forwarded string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/v1/pollinator/token", nil)
		req.Header.Set("Authorization", "Bearer "+bearer)
		if forwarded != "" {
			req.Header.Set("X-Forwarded-For", forwarded)
			req.Header.Set("Forwarded", "for="+forwarded)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	if got := request("botanist-key", "").Code; got != http.StatusUnauthorized {
		t.Fatalf("Botanist mint status = %d, want 401", got)
	}
	if got := request(fixture.root, "").Code; got != http.StatusOK {
		t.Fatalf("durable-root mint status = %d, want 200", got)
	}
	if got := request(fixture.root, "127.0.0.1").Code; got != http.StatusTooManyRequests {
		t.Fatalf("forwarded root request after burst status = %d, want 429", got)
	}
	current = current.Add(time.Second)
	if got := request(fixture.root, "203.0.113.4").Code; got != http.StatusOK {
		t.Fatalf("durable-root mint after rate refill status = %d, want 200", got)
	}
}

func newPublicIngressTestAccessToken(t *testing.T) (*core.StemSigner, string) {
	t.Helper()
	signer, err := core.LoadOrCreateStemSigner(t.TempDir())
	if err != nil {
		t.Fatalf("create Stem signer: %v", err)
	}
	token, err := signer.MintAccessToken("claude", time.Minute, core.AccessTokenScope{})
	if err != nil {
		t.Fatalf("mint public test access token: %v", err)
	}
	return signer, token
}

type publicIngressTestBody struct {
	reader                   io.Reader
	reads                    atomic.Int32
	authenticated            *atomic.Bool
	readBeforeAuthentication atomic.Bool
}

func newPublicIngressTestBody(body string) *publicIngressTestBody {
	return &publicIngressTestBody{reader: strings.NewReader(body)}
}

func (b *publicIngressTestBody) Read(p []byte) (int, error) {
	b.reads.Add(1)
	if b.authenticated != nil && !b.authenticated.Load() {
		b.readBeforeAuthentication.Store(true)
	}
	return b.reader.Read(p)
}

func (b *publicIngressTestBody) Close() error { return nil }

type publicIngressObservedVerifier struct {
	receptors.AccessTokenVerifier
	verified *atomic.Bool
}

func (v publicIngressObservedVerifier) VerifyAccessToken(token string) (core.AccessTokenClaims, bool) {
	claims, ok := v.AccessTokenVerifier.VerifyAccessToken(token)
	if ok {
		v.verified.Store(true)
	}
	return claims, ok
}
