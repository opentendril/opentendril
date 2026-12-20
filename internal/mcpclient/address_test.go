package mcpclient

import (
	"testing"
)

func TestResolveStemAddress(t *testing.T) {
	t.Run("defaults to loopback 18881", func(t *testing.T) {
		t.Setenv("TERROIR_HOST", "")
		t.Setenv("PORT", "")
		if got := ResolveStemAddress(""); got != "127.0.0.1:18881" {
			t.Fatalf("got %q, want 127.0.0.1:18881", got)
		}
	})

	t.Run("uses fallback host when TERROIR_HOST is unset", func(t *testing.T) {
		t.Setenv("TERROIR_HOST", "")
		t.Setenv("PORT", "9090")
		if got := ResolveStemAddress("10.0.0.2"); got != "10.0.0.2:9090" {
			t.Fatalf("got %q, want 10.0.0.2:9090", got)
		}
	})

	t.Run("TERROIR_HOST wins over fallback", func(t *testing.T) {
		t.Setenv("TERROIR_HOST", "192.0.2.10")
		t.Setenv("PORT", "8181")
		if got := ResolveStemAddress("10.0.0.2"); got != "192.0.2.10:8181" {
			t.Fatalf("got %q, want 192.0.2.10:8181", got)
		}
	})

	t.Run("strips a port already present on TERROIR_HOST", func(t *testing.T) {
		t.Setenv("TERROIR_HOST", "192.0.2.10:7777")
		t.Setenv("PORT", "8181")
		if got := ResolveStemAddress(""); got != "192.0.2.10:8181" {
			t.Fatalf("got %q, want 192.0.2.10:8181", got)
		}
	})
}

func TestValidateLocalGovernedEndpoint(t *testing.T) {
	for _, endpoint := range []string{
		"http://127.0.0.0:8080",
		"http://127.255.255.255:8080",
		"http://[::1]:8080",
	} {
		if err := ValidateLocalGovernedEndpoint(endpoint); err != nil {
			t.Errorf("ValidateLocalGovernedEndpoint(%q) = %v; want accepted", endpoint, err)
		}
	}

	for _, endpoint := range []string{
		"http://localhost:8080",
		"http://192.0.2.10:8080",
		"https://127.0.0.1:8080",
		"ftp://127.0.0.1:8080",
	} {
		if err := ValidateLocalGovernedEndpoint(endpoint); err == nil {
			t.Errorf("ValidateLocalGovernedEndpoint(%q) succeeded; want unsupported transport", endpoint)
		}
	}
}

func TestValidateGovernedEndpointReturnsTransportPosture(t *testing.T) {
	local := []string{
		"http://127.0.0.1:8080",
		"http://127.255.255.255:8080",
		"http://[::1]:8080",
	}
	for _, endpoint := range local {
		if got, err := ValidateGovernedEndpoint(endpoint); err != nil || got != PostureLocalLoopbackHTTP {
			t.Errorf("ValidateGovernedEndpoint(%q) = %q, %v; want local HTTP", endpoint, got, err)
		}
	}
	for _, endpoint := range []string{
		"https://stem.example:8443",
		"https://192.0.2.10:8443",
		"https://127.0.0.1:8443",
		"https://[::1]:8443",
	} {
		if got, err := ValidateGovernedEndpoint(endpoint); err != nil || got != PostureRemoteHTTPS {
			t.Errorf("ValidateGovernedEndpoint(%q) = %q, %v; want remote HTTPS", endpoint, got, err)
		}
	}
	for _, endpoint := range []string{
		"http://localhost:8080",
		"http://192.0.2.10:8080",
		"http://example.test:8080",
		"ftp://127.0.0.1:8080",
	} {
		if got, err := ValidateGovernedEndpoint(endpoint); err == nil || got != "" {
			t.Errorf("ValidateGovernedEndpoint(%q) = %q, %v; want refusal", endpoint, got, err)
		}
	}
}
