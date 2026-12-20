package main

import "sync/atomic"

type ingressState uint32

const (
	ingressDisabled ingressState = iota
	ingressUnavailable
	ingressAvailable
)

type transportReadiness struct {
	posture     string
	localHTTP   atomic.Uint32
	localUnix   atomic.Uint32
	remoteHTTPS atomic.Uint32
}

type readinessReport struct {
	CoreLive              bool              `json:"coreLive"`
	TransportAvailability map[string]string `json:"transportAvailability"`
	Ready                 bool              `json:"ready"`
}

func newTransportReadiness(posture string) *transportReadiness {
	readiness := &transportReadiness{posture: posture}
	readiness.localHTTP.Store(uint32(ingressUnavailable))
	readiness.localUnix.Store(uint32(ingressDisabled))
	readiness.remoteHTTPS.Store(uint32(ingressDisabled))
	return readiness
}

func (r *transportReadiness) setLocalHTTP(state ingressState) {
	if r != nil {
		r.localHTTP.Store(uint32(state))
	}
}

func (r *transportReadiness) setLocalUnix(state ingressState) {
	if r != nil {
		r.localUnix.Store(uint32(state))
	}
}

func (r *transportReadiness) setRemoteHTTPS(state ingressState) {
	if r != nil {
		r.remoteHTTPS.Store(uint32(state))
	}
}

func ingressAvailability(state uint32) string {
	switch ingressState(state) {
	case ingressUnavailable:
		return "unavailable"
	case ingressAvailable:
		return "available"
	default:
		return "disabled"
	}
}

func (r *transportReadiness) report() readinessReport {
	if r == nil {
		return readinessReport{
			CoreLive: true,
			TransportAvailability: map[string]string{
				"localHttp":   "unavailable",
				"localUnix":   "unavailable",
				"remoteHttps": "unavailable",
			},
			Ready: false,
		}
	}
	localHTTP := r.localHTTP.Load()
	localUnix := r.localUnix.Load()
	remoteHTTPS := r.remoteHTTPS.Load()
	posture := r.posture
	ready := ingressState(localHTTP) == ingressAvailable
	if posture == "remote-git" {
		ready = ready && ingressState(remoteHTTPS) == ingressAvailable
	}
	return readinessReport{
		CoreLive: true,
		TransportAvailability: map[string]string{
			"localHttp":   ingressAvailability(localHTTP),
			"localUnix":   ingressAvailability(localUnix),
			"remoteHttps": ingressAvailability(remoteHTTPS),
		},
		Ready: ready,
	}
}
