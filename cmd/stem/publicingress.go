package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/opentendril/opentendril/cmd/stem/internal/receptors"
)

const (
	publicPollinatorTokenPath  = "/v1/pollinator/token"
	publicPhytomerWatchPattern = "GET /v1/phytomers/{sessionId}/watch"
	publicMCPPath              = "/v1"

	maxExpandedMCPJSONDepth = 64
	maxExpandedMCPJSONKeys  = 256
)

// publicIngressLimits keeps resource governance at the public transport
// boundary. It does not carry Pollinator, grant, or capability authority.
type publicIngressLimits struct {
	maxTCPConnections          int
	readHeaderTimeout          time.Duration
	idleTimeout                time.Duration
	maxHeaderBytes             int
	ordinaryBodyBytes          int64
	gitApplyMCPBodyBytes       int64
	mintBodyBytes              int64
	maxRequests                int
	maxAuthenticatedAdmissions int
	maxObservations            int
	maxMintRequests            int
	mintRatePerSecond          float64
	mintBurst                  int
}

func defaultPublicIngressLimits() publicIngressLimits {
	return publicIngressLimits{
		maxTCPConnections:          128,
		readHeaderTimeout:          5 * time.Second,
		idleTimeout:                60 * time.Second,
		maxHeaderBytes:             32 << 10,
		ordinaryBodyBytes:          4 << 20,
		gitApplyMCPBodyBytes:       receptors.MaxGitApplyRequestBodyBytes,
		mintBodyBytes:              16 << 10,
		maxRequests:                64,
		maxAuthenticatedAdmissions: 32,
		maxObservations:            16,
		maxMintRequests:            8,
		mintRatePerSecond:          4,
		mintBurst:                  8,
	}
}

type publicIngress struct {
	limits       publicIngressLimits
	requests     ingressSlots
	admissions   ingressSlots
	observations ingressSlots
	mints        ingressSlots
	mintRate     *publicMintRateLimiter
}

func newPublicIngress(limits publicIngressLimits, now func() time.Time) *publicIngress {
	return &publicIngress{
		limits:       limits,
		requests:     newIngressSlots(limits.maxRequests),
		admissions:   newIngressSlots(limits.maxAuthenticatedAdmissions),
		observations: newIngressSlots(limits.maxObservations),
		mints:        newIngressSlots(limits.maxMintRequests),
		mintRate:     newPublicMintRateLimiter(limits.mintRatePerSecond, limits.mintBurst, now),
	}
}

// mcpOuterBodyBytes returns the outer POST /v1 transport ceiling. A zero or
// lowered gitApplyMCPBodyBytes never widens ordinaryBodyBytes.
func (p *publicIngress) mcpOuterBodyBytes() int64 {
	if p.limits.gitApplyMCPBodyBytes > p.limits.ordinaryBodyBytes {
		return p.limits.gitApplyMCPBodyBytes
	}
	return p.limits.ordinaryBodyBytes
}

// wrap bounds all public requests and body sizes. MaxBytesReader is installed
// without consuming the request, leaving the route's authentication middleware
// to run before any decoder or envelope classifier reads an ordinary governed
// body.
func (p *publicIngress) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		releaseRequest, ok := p.requests.tryAcquire()
		if !ok {
			http.Error(w, "public request capacity exhausted", http.StatusServiceUnavailable)
			return
		}
		defer releaseRequest()

		isMint := r.Method == http.MethodPost && r.URL.Path == publicPollinatorTokenPath
		if isMint {
			releaseMint, ok := p.mints.tryAcquire()
			if !ok {
				http.Error(w, "public token mint capacity exhausted", http.StatusServiceUnavailable)
				return
			}
			defer releaseMint()
			if !p.mintRate.allow() {
				http.Error(w, "public token mint rate exceeded", http.StatusTooManyRequests)
				return
			}
		}

		maxBodyBytes := p.limits.ordinaryBodyBytes
		if isMint {
			maxBodyBytes = p.limits.mintBodyBytes
		} else if r.Method == http.MethodPost && r.URL.Path == publicMCPPath {
			maxBodyBytes = p.mcpOuterBodyBytes()
		}
		if r.Body != nil {
			if r.ContentLength > maxBodyBytes {
				http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		}
		if isMint {
			_, _, cleanupBody, status := spoolUnknownLengthPublicBody(r)
			if status != 0 {
				writePublicBodyReadError(w, status)
				return
			}
			if cleanupBody != nil {
				defer cleanupBody()
			}
		}

		next.ServeHTTP(w, r)
	})
}

// authenticate acquires governed admission only after the existing short-lived
// access-token authenticator has proven a Pollen. A REST watch then takes its
// additional observation slot before entering WatchAuthority or Core. For
// POST /v1, bodies above ordinaryBodyBytes are allowed through only when strict
// bounded JSON-RPC inspection confirms an exact gitApply or git.apply call.
func (p *publicIngress) authenticate(verifier receptors.AccessTokenVerifier, next http.HandlerFunc) http.HandlerFunc {
	return withPollinatorAccessTokenAuth(verifier, func(w http.ResponseWriter, r *http.Request) {
		releaseAdmission, ok := p.admissions.tryAcquire()
		if !ok {
			http.Error(w, "public governed admission capacity exhausted", http.StatusServiceUnavailable)
			return
		}
		defer releaseAdmission()

		if r.Pattern == publicPhytomerWatchPattern {
			releaseObservation, ok := p.observations.tryAcquire()
			if !ok {
				http.Error(w, "public observation capacity exhausted", http.StatusServiceUnavailable)
				return
			}
			defer releaseObservation()
		}
		tempBody, written, cleanupBody, status := spoolUnknownLengthPublicBody(r)
		if status != 0 {
			writePublicBodyReadError(w, status)
			return
		}
		if cleanupBody != nil {
			defer cleanupBody()
		}
		if r.Method == http.MethodPost && r.URL.Path == publicMCPPath {
			if r.ContentLength < 0 {
				if written > p.limits.ordinaryBodyBytes {
					if tempBody == nil || !isAllowedExpandedGitApplyMCPEnvelope(tempBody.file) {
						writePublicBodyReadError(w, http.StatusRequestEntityTooLarge)
						return
					}
				}
			} else if r.ContentLength > p.limits.ordinaryBodyBytes {
				var expandedCleanup func()
				tempBody, written, expandedCleanup, status = spoolBoundedPublicBody(r)
				if status != 0 {
					writePublicBodyReadError(w, status)
					return
				}
				if expandedCleanup != nil {
					defer expandedCleanup()
				}
				if written > p.limits.ordinaryBodyBytes && (tempBody == nil || !isAllowedExpandedGitApplyMCPEnvelope(tempBody.file)) {
					writePublicBodyReadError(w, http.StatusRequestEntityTooLarge)
					return
				}
			} else if r.Body != nil {
				r.Body = http.MaxBytesReader(w, r.Body, p.limits.ordinaryBodyBytes)
			}
		}

		next(w, r)
	})
}

// spoolUnknownLengthPublicBody consumes unknown-length bodies through the
// already-installed MaxBytesReader before JSON decoders or governed handlers
// can accept a valid prefix and leave an oversized chunked tail unread.
func spoolUnknownLengthPublicBody(r *http.Request) (temporary *publicTemporaryRequestBody, written int64, cleanup func(), status int) {
	if r == nil || r.Body == nil || r.ContentLength >= 0 {
		return nil, 0, nil, 0
	}
	return spoolBoundedPublicBody(r)
}

// spoolBoundedPublicBody stages r.Body through the already-installed
// MaxBytesReader to a private temporary file rather than retaining it in
// memory, then rewinds it for downstream decoding.
func spoolBoundedPublicBody(r *http.Request) (temporary *publicTemporaryRequestBody, written int64, cleanup func(), status int) {
	if r == nil || r.Body == nil {
		return nil, 0, nil, 0
	}

	body := r.Body
	file, err := os.CreateTemp("", "opentendril-public-body-*")
	if err != nil {
		_ = body.Close()
		return nil, 0, nil, http.StatusServiceUnavailable
	}
	removePartial := func() {
		_ = file.Close()
		_ = os.Remove(file.Name())
		_ = body.Close()
	}

	buffer := make([]byte, 32<<10)
	noProgress := 0
	for {
		read, readErr := body.Read(buffer)
		if read > 0 {
			noProgress = 0
			if _, err := file.Write(buffer[:read]); err != nil {
				removePartial()
				return nil, 0, nil, http.StatusServiceUnavailable
			}
			written += int64(read)
		}
		if readErr != nil {
			if !errors.Is(readErr, io.EOF) {
				removePartial()
				var maxBytesError *http.MaxBytesError
				if errors.As(readErr, &maxBytesError) {
					return nil, 0, nil, http.StatusRequestEntityTooLarge
				}
				return nil, 0, nil, http.StatusBadRequest
			}
			break
		}
		if read == 0 {
			noProgress++
			if noProgress >= 100 {
				removePartial()
				return nil, 0, nil, http.StatusBadRequest
			}
		}
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		removePartial()
		return nil, 0, nil, http.StatusServiceUnavailable
	}
	_ = body.Close()
	temporaryBody := &publicTemporaryRequestBody{file: file, path: file.Name()}
	r.Body = temporaryBody
	return temporaryBody, written, func() { _ = temporaryBody.Close() }, 0
}

type expandedMCPJSONFrame struct {
	isObject bool
	isParams bool
	seen     map[string]struct{}
}

// isAllowedExpandedGitApplyMCPEnvelope reports whether file holds one valid
// UTF-8 JSON object representing an exact-case tools/call for "gitApply" or
// "git.apply", with no duplicate keys, no case-folded routing keys or tool
// names, bounded nesting and key counts, and no trailing non-whitespace tokens.
// It carries no Pollen, grant, or capability authority.
func isAllowedExpandedGitApplyMCPEnvelope(file *os.File) bool {
	if file == nil {
		return false
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return false
	}
	if !isValidUTF8Stream(file) {
		return false
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return false
	}

	decoder := json.NewDecoder(file)
	decoder.UseNumber()

	rootTok, err := decoder.Token()
	if err != nil {
		return false
	}
	rootDelim, ok := rootTok.(json.Delim)
	if !ok || rootDelim != '{' {
		return false
	}

	stack := []expandedMCPJSONFrame{{isObject: true, seen: make(map[string]struct{})}}
	totalKeys := 0
	methodCount := 0
	paramsCount := 0
	nameCount := 0

	pushContainer := func(delim json.Delim, isParams bool) bool {
		if len(stack)+1 > maxExpandedMCPJSONDepth {
			return false
		}
		frame := expandedMCPJSONFrame{isObject: delim == '{', isParams: isParams}
		if frame.isObject {
			frame.seen = make(map[string]struct{})
		}
		stack = append(stack, frame)
		return true
	}

	for len(stack) > 0 {
		frame := &stack[len(stack)-1]
		tok, err := decoder.Token()
		if err != nil {
			return false
		}

		if !frame.isObject {
			if delim, isDelim := tok.(json.Delim); isDelim {
				switch delim {
				case ']':
					stack = stack[:len(stack)-1]
				case '{', '[':
					if !pushContainer(delim, false) {
						return false
					}
				default:
					return false
				}
			}
			continue
		}

		if delim, isDelim := tok.(json.Delim); isDelim {
			if delim != '}' {
				return false
			}
			stack = stack[:len(stack)-1]
			continue
		}

		key, ok := tok.(string)
		if !ok {
			return false
		}
		totalKeys++
		if totalKeys > maxExpandedMCPJSONKeys {
			return false
		}
		if _, duplicate := frame.seen[key]; duplicate {
			return false
		}
		frame.seen[key] = struct{}{}

		isRoot := len(stack) == 1
		isParams := frame.isParams
		if isRoot {
			if (strings.EqualFold(key, "method") && key != "method") ||
				(strings.EqualFold(key, "params") && key != "params") {
				return false
			}
		} else if isParams {
			if strings.EqualFold(key, "name") && key != "name" {
				return false
			}
		}

		valTok, err := decoder.Token()
		if err != nil {
			return false
		}

		if isRoot && key == "method" {
			method, ok := valTok.(string)
			if !ok || method != "tools/call" {
				return false
			}
			methodCount++
			continue
		}
		if isRoot && key == "params" {
			delim, ok := valTok.(json.Delim)
			if !ok || delim != '{' {
				return false
			}
			paramsCount++
			if !pushContainer(delim, true) {
				return false
			}
			continue
		}
		if isParams && key == "name" {
			name, ok := valTok.(string)
			if !ok || (name != "gitApply" && name != "git.apply") {
				return false
			}
			nameCount++
			continue
		}

		if delim, isDelim := valTok.(json.Delim); isDelim {
			if delim != '{' && delim != '[' {
				return false
			}
			if !pushContainer(delim, false) {
				return false
			}
		}
	}

	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return false
	}
	if methodCount != 1 || paramsCount != 1 || nameCount != 1 {
		return false
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return false
	}
	return true
}

// isValidUTF8Stream checks raw wire bytes in bounded chunks while preserving
// incomplete trailing runes across chunk boundaries.
func isValidUTF8Stream(r io.Reader) bool {
	buffer := make([]byte, 32<<10)
	var carry [utf8.UTFMax]byte
	carryLen := 0
	for {
		read, readErr := r.Read(buffer)
		if read > 0 {
			data := buffer[:read]
			if carryLen > 0 {
				combined := make([]byte, carryLen+read)
				copy(combined, carry[:carryLen])
				copy(combined[carryLen:], data)
				data = combined
				carryLen = 0
			}
			if readErr == nil {
				keep := 0
				for back := 1; back < utf8.UTFMax && back <= len(data); back++ {
					if utf8.RuneStart(data[len(data)-back]) {
						if !utf8.FullRune(data[len(data)-back:]) {
							keep = back
						}
						break
					}
				}
				if keep > 0 {
					carryLen = copy(carry[:], data[len(data)-keep:])
					data = data[:len(data)-keep]
				}
			}
			if !utf8.Valid(data) {
				return false
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return carryLen == 0
			}
			return false
		}
	}
}

func writePublicBodyReadError(w http.ResponseWriter, status int) {
	switch status {
	case http.StatusRequestEntityTooLarge:
		http.Error(w, "request body too large", status)
	case http.StatusServiceUnavailable:
		http.Error(w, "public request body could not be staged", status)
	default:
		http.Error(w, "invalid request body", http.StatusBadRequest)
	}
}

type publicTemporaryRequestBody struct {
	file      *os.File
	path      string
	closeOnce sync.Once
	closeErr  error
}

func (b *publicTemporaryRequestBody) Read(p []byte) (int, error) {
	return b.file.Read(p)
}

func (b *publicTemporaryRequestBody) Close() error {
	b.closeOnce.Do(func() {
		b.closeErr = b.file.Close()
		if err := os.Remove(b.path); err != nil && !os.IsNotExist(err) && b.closeErr == nil {
			b.closeErr = err
		}
	})
	return b.closeErr
}

type ingressSlots struct {
	active chan struct{}
}

func newIngressSlots(limit int) ingressSlots {
	if limit < 0 {
		limit = 0
	}
	return ingressSlots{active: make(chan struct{}, limit)}
}

func (s ingressSlots) tryAcquire() (func(), bool) {
	select {
	case s.active <- struct{}{}:
		var once sync.Once
		return func() {
			once.Do(func() { <-s.active })
		}, true
	default:
		return nil, false
	}
}

type publicMintRateLimiter struct {
	mu      sync.Mutex
	rate    float64
	burst   float64
	tokens  float64
	last    time.Time
	nowFunc func() time.Time
}

func newPublicMintRateLimiter(ratePerSecond float64, burst int, now func() time.Time) *publicMintRateLimiter {
	if now == nil {
		now = time.Now
	}
	currentTime := now()
	return &publicMintRateLimiter{
		rate:    ratePerSecond,
		burst:   float64(burst),
		tokens:  float64(burst),
		last:    currentTime,
		nowFunc: now,
	}
}

func (l *publicMintRateLimiter) allow() bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.nowFunc()
	if elapsed := now.Sub(l.last); elapsed > 0 {
		l.tokens += elapsed.Seconds() * l.rate
		if l.tokens > l.burst {
			l.tokens = l.burst
		}
		l.last = now
	}
	if l.tokens < 1 {
		return false
	}
	l.tokens--
	return true
}
