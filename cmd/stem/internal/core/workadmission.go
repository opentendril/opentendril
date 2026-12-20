package core

import (
	"errors"
	"sync"
)

var (
	// ErrWorkAdmissionClosed means the Stem is quiescing for an installation
	// upgrade and will not admit new execution work.
	ErrWorkAdmissionClosed = errors.New("Stem work admission is closed for upgrade")
	// ErrWorkAdmissionActive means active execution or an exclusive workspace
	// mutation prevents admitting conflicting work right now.
	ErrWorkAdmissionActive = errors.New("active execution or workspace mutation prevents conflicting work")
	// ErrWorkInProgress means upgrade admission was closed, but already-admitted
	// work remains active. The gate has been reopened before this error returns.
	ErrWorkInProgress = errors.New("active work prevents upgrade")
	// ErrWorkAdmissionAlreadyClosed prevents a second maintenance caller from
	// taking ownership of a gate already held for upgrade.
	ErrWorkAdmissionAlreadyClosed = errors.New("Stem work admission is already closed")
	// ErrWorkAdmissionOwnership means a maintenance operation did not own the
	// currently closed work-admission gate.
	ErrWorkAdmissionOwnership = errors.New("Stem work admission is owned by another maintenance operation")
)

// WorkAdmission is Stem-owned lifecycle state for long-running execution.
// It is not a governed capability and grants no installation authority.
type WorkAdmission struct {
	mu       sync.Mutex
	closed   bool
	mutating bool
	active   int
	owner    string
}

// WorkAdmissionSnapshot is the read-only state included in the Botanist
// lifecycle inventory.
type WorkAdmissionSnapshot struct {
	State      string `json:"state"`
	ActiveWork int    `json:"activeWork"`
}

// NewWorkAdmission creates an open Stem work-admission gate.
func NewWorkAdmission() *WorkAdmission { return &WorkAdmission{} }

// admit atomically rejects work after upgrade quiescence begins, or returns a
// lease whose lifetime accounts for the admitted work.
func (g *WorkAdmission) admit() (*workLease, error) {
	if g == nil {
		return &workLease{}, nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return nil, ErrWorkAdmissionClosed
	}
	if g.mutating {
		return nil, ErrWorkAdmissionActive
	}
	g.active++
	return &workLease{gate: g, refs: 1}, nil
}

// admitExclusive admits a short-lived workspace mutation only when upgrade
// quiescence is not active and no other execution or mutation lease is held.
// While held, new execution work, competing mutations, and upgrade quiescence
// are refused atomically.
func (g *WorkAdmission) admitExclusive() (*workLease, error) {
	if g == nil {
		return &workLease{}, nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return nil, ErrWorkAdmissionClosed
	}
	if g.active != 0 || g.mutating {
		return nil, ErrWorkAdmissionActive
	}
	g.mutating = true
	g.active++
	return &workLease{gate: g, refs: 1, mutating: true}, nil
}

// CloseForUpgrade prevents new work admission before checking the active
// count. If work exists, ordinary admission is restored atomically before the
// refusal is returned. A successful zero-work check leaves admission closed
// until Resume is called or this Stem process shuts down.
func (g *WorkAdmission) CloseForUpgrade(owner string) (int, error) {
	if g == nil {
		return 0, errors.New("Stem work admission is not wired")
	}
	if owner == "" {
		return 0, errors.New("Stem work admission owner token is empty")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return g.active, ErrWorkAdmissionAlreadyClosed
	}
	g.closed = true
	g.owner = owner
	if g.active != 0 {
		active := g.active
		g.closed = false
		g.owner = ""
		return active, ErrWorkInProgress
	}
	return 0, nil
}

// Resume restores normal work admission only for the maintenance operation
// that closed it. A stale or competing cleanup must not reopen another
// operation's gate.
func (g *WorkAdmission) Resume(owner string) error {
	if g == nil {
		return errors.New("Stem work admission is not wired")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.closed || owner == "" || g.owner != owner {
		return ErrWorkAdmissionOwnership
	}
	g.closed = false
	g.owner = ""
	return nil
}

// Snapshot returns the current admission state without changing it.
func (g *WorkAdmission) Snapshot() WorkAdmissionSnapshot {
	if g == nil {
		return WorkAdmissionSnapshot{State: "unavailable"}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	state := "open"
	if g.closed {
		state = "closed"
	}
	return WorkAdmissionSnapshot{State: state, ActiveWork: g.active}
}

type workLease struct {
	gate     *WorkAdmission
	mu       sync.Mutex
	refs     int
	mutating bool
}

// retain transfers a live admission lease to asynchronous work without
// reopening the gate or creating a gap between dispatch and execution.
func (l *workLease) retain() {
	if l == nil || l.gate == nil {
		return
	}
	l.mu.Lock()
	l.refs++
	l.mu.Unlock()
}

func (l *workLease) release() {
	if l == nil || l.gate == nil {
		return
	}
	l.mu.Lock()
	if l.refs <= 0 {
		l.mu.Unlock()
		return
	}
	l.refs--
	last := l.refs == 0
	l.mu.Unlock()
	if !last {
		return
	}
	l.gate.mu.Lock()
	if l.mutating {
		l.gate.mutating = false
	}
	if l.gate.active > 0 {
		l.gate.active--
	}
	l.gate.mu.Unlock()
}

// WithWorkAdmission attaches the Stem lifecycle gate to execution methods.
func (s *Service) WithWorkAdmission(admission *WorkAdmission) *Service {
	if s != nil {
		s.workAdmission = admission
	}
	return s
}

func (s *Service) admitWork() (*workLease, error) {
	if s == nil || s.workAdmission == nil {
		return &workLease{}, nil
	}
	return s.workAdmission.admit()
}

func (s *Service) admitExclusiveWork() (*workLease, error) {
	if s == nil || s.workAdmission == nil {
		return &workLease{}, nil
	}
	return s.workAdmission.admitExclusive()
}
