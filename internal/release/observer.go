package release

import (
	"context"
	"strings"
	"sync"
	"time"
)

// Observer owns only non-authoritative release availability; it never
// installs or mutates release artifacts.
type Observer struct {
	installed string
	client    *Client
	refreshMu sync.Mutex
	mu        sync.RWMutex
	state     Observation
	now       func() time.Time
}

func NewObserver(installed string, client *Client) *Observer {
	if client == nil {
		client = NewClient()
	}
	return &Observer{
		installed: installed,
		client:    client,
		now:       time.Now,
		state: Observation{
			InstalledVersion: installed,
			State:            "unknown",
		},
	}
}

// NewObserverWithSnapshot restores a previously observed value for the
// standalone MCP cache while retaining the current executable identity.
func NewObserverWithSnapshot(installed string, client *Client, snapshot Observation) *Observer {
	o := NewObserver(installed, client)
	if snapshot.State != "" {
		snapshot.InstalledVersion = installed
		o.state = snapshot
	}
	return o
}

// Snapshot returns a copy of the latest observed state.
func (o *Observer) Snapshot() Observation {
	if o == nil {
		return Observation{State: "unavailable", Diagnostic: "release observation is not configured"}
	}
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.state
}

// Refresh performs one bounded discovery attempt. Discovery errors remain an
// observation and do not affect the Stem's operation.
func (o *Observer) Refresh(ctx context.Context) error {
	if o == nil {
		return nil
	}
	o.refreshMu.Lock()
	defer o.refreshMu.Unlock()
	checkedAt := o.now().UTC()
	releaseInfo, err := o.client.Latest(ctx)
	o.mu.Lock()
	defer o.mu.Unlock()
	o.state.InstalledVersion = o.installed
	o.state.CheckedAt = checkedAt
	if err != nil {
		o.state.Diagnostic = trimDiagnostic(err.Error())
		if o.state.LastSuccessfulCheck.IsZero() {
			o.state.State = "unavailable"
		} else {
			o.state.State = "stale"
		}
		return err
	}
	o.state.AvailableVersion = releaseInfo.Version
	o.state.LastSuccessfulCheck = checkedAt
	o.state.Diagnostic = ""
	comparison, compareErr := CompareVersions(o.installed, releaseInfo.Version)
	if compareErr != nil {
		o.state.State = "available"
		o.state.Diagnostic = "installed development version cannot be compared for upgrade"
	} else if comparison >= 0 {
		o.state.State = "current"
	} else {
		o.state.State = "available"
	}
	return nil
}

// Start initiates release discovery asynchronously, then refreshes daily.
func (o *Observer) Start(ctx context.Context) {
	o.StartWithCallback(ctx, nil)
}

// StartWithCallback refreshes immediately without blocking its caller, then
// retries failed observations after RetryInterval and successful ones daily.
// The callback runs on the observer goroutine and must not block for long.
func (o *Observer) StartWithCallback(ctx context.Context, callback func(Observation)) {
	if o == nil {
		return
	}
	go func() {
		for {
			var err error
			if RefreshDue(o.Snapshot(), o.now()) {
				err = o.Refresh(ctx)
			}
			if callback != nil {
				callback(o.Snapshot())
			}
			wait := RefreshInterval
			if err != nil {
				wait = RetryInterval
			}
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
	}()
}

// RefreshDue reports whether an invocation should retry discovery. Failed
// checks use a bounded retry interval; successful checks use the daily cadence.
func RefreshDue(observation Observation, now time.Time) bool {
	if observation.CheckedAt.IsZero() {
		return true
	}
	if observation.State == "stale" || observation.State == "unavailable" {
		return now.Sub(observation.CheckedAt) >= RetryInterval
	}
	return now.Sub(observation.LastSuccessfulCheck) >= RefreshInterval
}

func trimDiagnostic(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 240 {
		return value[:240]
	}
	return value
}
