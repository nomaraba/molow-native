// Package netclient provides a resilient HTTP client with private-IP DNS
// hijacking protection, DoH fallback (1.1.1.1 and 8.8.8.8), and error
// sanitization that redacts session tokens.
package netclient

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const AppUserAgent = "KaSaW/0.1 (mygo)"

type dohCacheEntry struct {
	ips     []string
	expires time.Time
}

// ResilientTransport prevents router DNS hijacking (such as mediarouter.home)
// by refusing private IPs for public hostnames and falling back to DoH over
// 1.1.1.1 and 8.8.8.8 while keeping strict TLS hostname verification.
type ResilientTransport struct {
	base      *http.Transport
	dohClient *http.Client
	dialer    *net.Dialer

	mu       sync.Mutex
	dohCache map[string]dohCacheEntry
}

// NewResilientTransport constructs a RoundTripper with DoH fallback.
func NewResilientTransport() *ResilientTransport {
	rt := &ResilientTransport{
		dialer:   &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second},
		dohCache: make(map[string]dohCacheEntry),
	}
	rt.dohClient = &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			DialContext: (&net.Dialer{Timeout: 4 * time.Second}).DialContext,
		},
	}
	rt.base = &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           rt.dialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          32,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	return rt
}

// NewResilientHTTPClient returns an http.Client backed by ResilientTransport.
func NewResilientHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:   timeout,
		Transport: NewResilientTransport(),
	}
}

func isLocalOrPrivateHost(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	if h == "" || h == "localhost" {
		return true
	}
	for _, sfx := range []string{".local", ".lan", ".home", ".internal", ".localhost"} {
		if strings.HasSuffix(h, sfx) {
			return true
		}
	}
	if ip := net.ParseIP(h); ip != nil {
		return true
	}
	return false
}

// IsPrivateOrLinkLocalIP reports whether ip is non-routable on the public internet.
func IsPrivateOrLinkLocalIP(ip net.IP) bool {
	return !isPublicRoutableIP(ip)
}

func isPublicRoutableIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	return !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() && !ip.IsLinkLocalMulticast() && !ip.IsMulticast() && !ip.IsUnspecified()
}

func (rt *ResilientTransport) cachedDoH(host string) ([]string, bool) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	ent, ok := rt.dohCache[host]
	if !ok || time.Now().After(ent.expires) || len(ent.ips) == 0 {
		return nil, false
	}
	return append([]string(nil), ent.ips...), true
}

func (rt *ResilientTransport) storeDoH(host string, ips []string, ttlSec int) {
	if len(ips) == 0 {
		return
	}
	ttl := time.Duration(ttlSec) * time.Second
	if ttl < 30*time.Second {
		ttl = 5 * time.Minute
	}
	if ttl > 15*time.Minute {
		ttl = 15 * time.Minute
	}
	rt.mu.Lock()
	rt.dohCache[host] = dohCacheEntry{
		ips:     append([]string(nil), ips...),
		expires: time.Now().Add(ttl),
	}
	rt.mu.Unlock()
}

func (rt *ResilientTransport) dialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return rt.dialer.DialContext(ctx, network, addr)
	}
	if isLocalOrPrivateHost(host) {
		return rt.dialer.DialContext(ctx, network, addr)
	}
	if ips, ok := rt.cachedDoH(host); ok {
		if conn, err := rt.dialIPList(ctx, network, ips, port); err == nil {
			return conn, nil
		}
	}
	resolved, sysErr := net.DefaultResolver.LookupIPAddr(ctx, host)
	if sysErr == nil {
		var publicIPs []string
		for _, r := range resolved {
			if isPublicRoutableIP(r.IP) {
				publicIPs = append(publicIPs, r.IP.String())
			}
		}
		if len(publicIPs) > 0 {
			if conn, err := rt.dialIPList(ctx, network, publicIPs, port); err == nil {
				return conn, nil
			}
		}
	}
	if dohIPs, ttl, err := rt.lookupDoH(ctx, host); err == nil && len(dohIPs) > 0 {
		rt.storeDoH(host, dohIPs, ttl)
		return rt.dialIPList(ctx, network, dohIPs, port)
	}
	if sysErr != nil {
		return nil, sysErr
	}
	return nil, fmt.Errorf("dns lookup for %s returned no public addresses", host)
}

func (rt *ResilientTransport) dialIPList(ctx context.Context, network string, ips []string, port string) (net.Conn, error) {
	var lastErr error
	for _, ip := range ips {
		conn, err := rt.dialer.DialContext(ctx, network, net.JoinHostPort(ip, port))
		if err == nil {
			return conn, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

func (rt *ResilientTransport) lookupDoH(ctx context.Context, host string) ([]string, int, error) {
	endpoints := []string{
		"https://1.1.1.1/dns-query?name=" + url.QueryEscape(host) + "&type=A",
		"https://8.8.8.8/resolve?name=" + url.QueryEscape(host) + "&type=A",
		"https://1.1.1.1/dns-query?name=" + url.QueryEscape(host) + "&type=AAAA",
	}
	for _, ep := range endpoints {
		ips, ttl, err := rt.queryDoHEndpoint(ctx, ep)
		if err == nil && len(ips) > 0 {
			return ips, ttl, nil
		}
	}
	return nil, 0, fmt.Errorf("doh lookup failed for %s", host)
}

func (rt *ResilientTransport) queryDoHEndpoint(ctx context.Context, endpoint string) ([]string, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "application/dns-json")
	req.Header.Set("User-Agent", AppUserAgent)

	resp, err := rt.dohClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, 0, fmt.Errorf("doh status %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return nil, 0, err
	}
	var parsed struct {
		Status int `json:"Status"`
		Answer []struct {
			Type int    `json:"type"`
			TTL  int    `json:"TTL"`
			Data string `json:"data"`
		} `json:"Answer"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || parsed.Status != 0 {
		return nil, 0, errors.New("invalid doh answer")
	}
	var ips []string
	minTTL := 300
	for _, ans := range parsed.Answer {
		if ans.Type != 1 && ans.Type != 28 {
			continue
		}
		ip := net.ParseIP(strings.TrimSpace(ans.Data))
		if isPublicRoutableIP(ip) {
			ips = append(ips, ip.String())
			if ans.TTL > 0 && ans.TTL < minTTL {
				minTTL = ans.TTL
			}
		}
	}
	return ips, minTTL, nil
}

// RoundTrip sends the request and retries once via DoH if system DNS returned a
// spoofed IP with a TLS certificate error.
func (rt *ResilientTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Header.Get("User-Agent") == "" {
		req = req.Clone(req.Context())
		req.Header.Set("User-Agent", AppUserAgent)
	}
	resp, err := rt.base.RoundTrip(req)
	if err == nil {
		return resp, nil
	}
	host := req.URL.Hostname()
	if isLocalOrPrivateHost(host) || !isTLSError(err) {
		return nil, err
	}
	if _, alreadyDoH := rt.cachedDoH(host); alreadyDoH {
		return nil, err
	}
	if req.Body != nil && req.GetBody == nil {
		return nil, err
	}
	dohIPs, ttl, dohErr := rt.lookupDoH(req.Context(), host)
	if dohErr != nil || len(dohIPs) == 0 {
		return nil, err
	}
	rt.storeDoH(host, dohIPs, ttl)
	rt.base.CloseIdleConnections()

	retryReq := req.Clone(req.Context())
	if req.GetBody != nil {
		body, berr := req.GetBody()
		if berr != nil {
			return nil, err
		}
		retryReq.Body = body
	}
	return rt.base.RoundTrip(retryReq)
}

func isTLSError(err error) bool {
	var hostErr x509.HostnameError
	var certErr x509.CertificateInvalidError
	var authErr x509.UnknownAuthorityError
	return errors.As(err, &hostErr) || errors.As(err, &certErr) || errors.As(err, &authErr)
}

// SanitizeNetError removes sensitive query tokens such as ?s= and turns raw TLS
// router-interception errors into readable messages.
func SanitizeNetError(err error) string {
	if err == nil {
		return ""
	}
	var hostErr x509.HostnameError
	if errors.As(err, &hostErr) {
		certNames := ""
		if hostErr.Certificate != nil {
			certNames = strings.Join(hostErr.Certificate.DNSNames, ", ")
			if certNames == "" {
				certNames = hostErr.Certificate.Subject.CommonName
			}
		}
		if certNames != "" {
			return fmt.Sprintf("Network or router intercepted HTTPS for %s (got certificate for %s). Check your connection or DNS and retry.", hostErr.Host, certNames)
		}
		return fmt.Sprintf("TLS certificate mismatch for %s. Check your network or try another server.", hostErr.Host)
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		cleanURL := redactURL(urlErr.URL)
		return fmt.Sprintf("%s %s: %v", urlErr.Op, cleanURL, urlErr.Err)
	}
	return err.Error()
}

func redactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	q := u.Query()
	if q.Has("s") {
		q.Set("s", "[redacted]")
		u.RawQuery = q.Encode()
	}
	return u.String()
}
