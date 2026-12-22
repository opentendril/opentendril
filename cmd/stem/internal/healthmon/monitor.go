package healthmon

import (
	"context"
	"sync"
	"time"

	"github.com/opentendril/opentendril/cmd/stem/internal/eventbus"
)

type HealthCheck interface {
	Name() string
	Check(ctx context.Context) CheckResult
}

type CheckResult struct {
	Healthy bool                   `json:"healthy"`
	Message string                 `json:"message"`
	Data    map[string]interface{} `json:"data,omitempty"`
}

type HealthReport struct {
	Timestamp         time.Time              `json:"timestamp"`
	Overall           bool                   `json:"overall"`
	DeploymentPosture string                 `json:"deploymentPosture"`
	RequiredHealthy   bool                   `json:"requiredHealthy"`
	Results           map[string]CheckResult `json:"results"`
}

type Monitor struct {
	bus      *eventbus.Bus
	interval time.Duration
	checks   []HealthCheck
	posture  string

	mu          sync.Mutex
	hasRun      bool
	lastOverall bool
}

func New(bus *eventbus.Bus, interval time.Duration) *Monitor {
	return NewWithPosture(bus, interval, "full")
}

// NewWithPosture creates a monitor whose aggregate diagnostic contract remains
// unchanged while also calculating authoritative required-health evidence for
// the resolved Stem deployment posture.
func NewWithPosture(bus *eventbus.Bus, interval time.Duration, posture string) *Monitor {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	return &Monitor{
		bus:      bus,
		interval: interval,
		checks:   make([]HealthCheck, 0),
		posture:  posture,
	}
}

func (m *Monitor) RegisterCheck(check HealthCheck) {
	if m == nil || check == nil {
		return
	}
	m.checks = append(m.checks, check)
}

func (m *Monitor) Start(ctx context.Context) {
	if m == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}

	go func() {
		m.runAndPublish(ctx)
		ticker := time.NewTicker(m.interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.runAndPublish(ctx)
			}
		}
	}()
}

func (m *Monitor) RunOnce(ctx context.Context) HealthReport {
	if ctx == nil {
		ctx = context.Background()
	}

	checks := []HealthCheck(nil)
	posture := "full"
	if m != nil {
		checks = m.checks
		posture = m.posture
	}
	report := HealthReport{
		Timestamp:         time.Now().UTC(),
		Overall:           true,
		DeploymentPosture: posture,
		RequiredHealthy:   posture == "full" || posture == "remote-git",
		Results:           make(map[string]CheckResult, len(checks)),
	}
	requiredChecks := map[string]bool{
		"disk-space": true,
		"memory":     true,
		"workspace":  true,
	}
	if posture == "full" {
		requiredChecks["docker-daemon"] = true
		requiredChecks["api-key"] = true
	}

	for _, check := range checks {
		name := check.Name()
		result := check.Check(ctx)
		report.Results[name] = result
		delete(requiredChecks, name)
		if !result.Healthy {
			report.Overall = false
			if posture != "remote-git" || (name != "docker-daemon" && name != "api-key") {
				report.RequiredHealthy = false
			}
		}
	}
	if len(requiredChecks) != 0 {
		report.RequiredHealthy = false
	}

	return report
}

func (m *Monitor) runAndPublish(ctx context.Context) HealthReport {
	report := m.RunOnce(ctx)

	m.mu.Lock()
	hadRun := m.hasRun
	wasHealthy := m.lastOverall
	m.hasRun = true
	m.lastOverall = report.Overall
	m.mu.Unlock()

	m.publish(eventbus.EventHealthCheck, report)
	switch {
	case !report.Overall:
		m.publish(eventbus.EventHealthDegraded, report)
	case hadRun && !wasHealthy:
		m.publish(eventbus.EventHealthRecovered, report)
	}
	return report
}

// RunOnceAndPublish executes all registered checks exactly once, publishes
// EventHealthCheck (and EventHealthDegraded when unhealthy) onto the bus, and
// returns the report. It is the on-demand equivalent of the ticker loop driven
// by Start: both paths share one set of registered checks and one bus wiring.
func (m *Monitor) RunOnceAndPublish(ctx context.Context) HealthReport {
	if ctx == nil {
		ctx = context.Background()
	}
	return m.runAndPublish(ctx)
}

func (m *Monitor) publish(eventType eventbus.EventType, report HealthReport) {
	if m == nil || m.bus == nil {
		return
	}
	m.bus.Publish(eventbus.Event{
		Type:   eventType,
		Source: "healthmon",
		Data: map[string]interface{}{
			"report": report,
		},
	})
}
