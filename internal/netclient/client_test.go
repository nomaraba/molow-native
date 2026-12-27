package netclient

import (
	"crypto/x509"
	"net"
	"net/url"
	"strings"
	"testing"
)

func TestSanitizeNetErrorAndRouterGuard(t *testing.T) {
	if !IsPrivateOrLinkLocalIP(net.ParseIP("192.168.1.1")) {
		t.Fatalf("192.168.1.1 must be treated as private")
	}
	if !IsPrivateOrLinkLocalIP(net.ParseIP("10.0.0.1")) {
		t.Fatalf("10.0.0.1 must be treated as private")
	}
	if IsPrivateOrLinkLocalIP(net.ParseIP("104.21.67.253")) {
		t.Fatalf("104.21.67.253 must be treated as public routable")
	}

	routerErr := &url.Error{
		Op:  "Get",
		URL: "https://conductor.monochrome.st/catalog/search/tracks?q=tuyu&s=secret-session-token",
		Err: x509.HostnameError{
			Host: "conductor.monochrome.st",
			Certificate: &x509.Certificate{
				DNSNames: []string{"mediarouter.home", "mediarouter1.home"},
			},
		},
	}
	msg := SanitizeNetError(routerErr)
	if strings.Contains(msg, "secret-session-token") {
		t.Fatalf("sanitized error leaked session token: %q", msg)
	}
	if !strings.Contains(msg, "mediarouter.home") {
		t.Fatalf("expected router certificate hint in message, got %q", msg)
	}
}
