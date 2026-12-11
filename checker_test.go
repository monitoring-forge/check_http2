package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestExpectedStatusCodeMatched(t *testing.T) {
	opt := Opt{Expect: "HTTP/1.1 200,HTTP/2.0 200"}

	got := opt.ExpectedStatusCode("HTTP/2.0 200 OK")
	if got != "HTTP/2.0 200" {
		t.Fatalf("expectedStatusCode() = %q, want %q", got, "HTTP/2.0 200")
	}
}

func TestExpectedStatusCodeNoMatch(t *testing.T) {
	opt := Opt{Expect: "HTTP/1.1 200,HTTP/2.0 200"}

	got := opt.ExpectedStatusCode("HTTP/1.1 500 Internal Server Error")
	if got != "" {
		t.Fatalf("expectedStatusCode() = %q, want empty", got)
	}
}

func TestExpectedStatusCodeReturnsFirstMatch(t *testing.T) {
	opt := Opt{Expect: "HTTP/,HTTP/2.0 200"}

	got := opt.ExpectedStatusCode("HTTP/2.0 200 OK")
	if got != "HTTP/" {
		t.Fatalf("expectedStatusCode() = %q, want %q", got, "HTTP/")
	}
}

// BuildRequest tests
func TestBuildRequest(t *testing.T) {
	opt := Opt{
		Hostname:      "example.com",
		URI:           "/path",
		Method:        "POST",
		UserAgent:     "test-agent",
		Authorization: "user:pass",
		Port:          80,
	}

	ctx := context.Background()
	req, err := opt.BuildRequest(ctx)
	if err != nil {
		t.Fatalf("BuildRequest() error = %v", err)
	}

	if req.Method != "POST" {
		t.Fatalf("BuildRequest() Method = %q, want %q", req.Method, "POST")
	}

	if req.URL.String() != "http://example.com/path" {
		t.Fatalf("BuildRequest() URL = %q, want %q", req.URL.String(), "http://example.com/path")
	}

	if req.Header.Get("User-Agent") != "test-agent" {
		t.Fatalf("BuildRequest() User-Agent = %q, want %q", req.Header.Get("User-Agent"), "test-agent")
	}

	username, password, ok := req.BasicAuth()
	if !ok || username != "user" || password != "pass" {
		t.Fatalf("BuildRequest() BasicAuth = (%q, %q), want (%q, %q)", username, password, "user", "pass")
	}
}

// BuildRequestTest with SSL and SNI
func TestBuildRequestWithSSLAndSNI(t *testing.T) {
	opt := Opt{
		Hostname:  "example.com",
		URI:       "/path",
		Method:    "GET",
		UserAgent: "test-agent",
		SSL:       true,
		SNI:       true,
		Port:      443,
	}

	ctx := context.Background()
	req, err := opt.BuildRequest(ctx)
	if err != nil {
		t.Fatalf("BuildRequest() error = %v", err)
	}

	if req.URL.String() != "https://example.com/path" {
		t.Fatalf("BuildRequest() URL = %q, want %q", req.URL.String(), "https://example.com/path")
	}
}

// BuildRequestTest with invalid authorization
func TestBuildRequestWithInvalidAuthorization(t *testing.T) {
	opt := Opt{
		Hostname:      "example.com",
		URI:           "/path",
		Method:        "GET",
		UserAgent:     "test-agent",
		Authorization: "invalid-authorization",
	}

	ctx := context.Background()
	_, err := opt.BuildRequest(ctx)
	if err == nil {
		t.Fatalf("BuildRequest() error = nil, want non-nil")
	}
	if err.Error() != "invalid authorization args" {
		t.Fatalf("BuildRequest() error = %q, want %q", err.Error(), "invalid authorization args")
	}
}

func getTransport(opt *Opt) (*http.Transport, error) {
	tripper := opt.MakeTransport()
	if tripper == nil {
		return nil, fmt.Errorf("MakeTransport() returned nil")
	}
	transport, ok := tripper.(*http.Transport)
	if !ok {
		return nil, fmt.Errorf("MakeTransport() returned non-http.Transport")
	}
	return transport, nil
}

// MakeTransport tests
func TestMakeTransport(t *testing.T) {
	opt := Opt{
		SSL:      true,
		SNI:      true,
		Hostname: "example.com:443",
	}
	transport, err := getTransport(&opt)
	if err != nil {
		t.Fatalf("MakeTransport() error = %v", err)
	}
	if transport.TLSClientConfig.ServerName != "example.com" {
		t.Fatalf("MakeTransport() TLSClientConfig.ServerName = %q, want %q", transport.TLSClientConfig.ServerName, "example.com")
	}
}

// MakeTransport tests with TLSMaxVersion
func TestMakeTransportWithTLSMaxVersion(t *testing.T) {
	{
		opt := Opt{
			SSL:           true,
			TLSMaxVersion: "1.2",
		}
		transport, err := getTransport(&opt)
		if err != nil {
			t.Fatalf("MakeTransport() error = %v", err)
		}
		if transport.TLSClientConfig.MaxVersion != tls.VersionTLS12 {
			t.Fatalf("MakeTransport() TLSClientConfig.MaxVersion = %d, want %d", transport.TLSClientConfig.MaxVersion, tls.VersionTLS12)
		}
	}
	{
		opt := Opt{
			SSL:           true,
			TLSMaxVersion: "1.3",
		}
		transport, err := getTransport(&opt)
		if err != nil {
			t.Fatalf("MakeTransport() error = %v", err)
		}
		if transport.TLSClientConfig.MaxVersion != tls.VersionTLS13 {
			t.Fatalf("MakeTransport() TLSClientConfig.MaxVersion = %d, want %d", transport.TLSClientConfig.MaxVersion, tls.VersionTLS13)
		}
	}
	{
		opt := Opt{
			SSL:           true,
			TLSMaxVersion: "1.1",
		}
		transport, err := getTransport(&opt)
		if err != nil {
			t.Fatalf("MakeTransport() error = %v", err)
		}
		if transport.TLSClientConfig.MaxVersion != tls.VersionTLS11 {
			t.Fatalf("MakeTransport() TLSClientConfig.MaxVersion = %d, want %d", transport.TLSClientConfig.MaxVersion, tls.VersionTLS11)
		}
		if transport.TLSClientConfig.MinVersion != tls.VersionTLS11 {
			t.Fatalf("MakeTransport() TLSClientConfig.MinVersion = %d, want %d", transport.TLSClientConfig.MinVersion, tls.VersionTLS11)
		}
	}
}

// MakeTransport tests with VerifySSL false
func TestMakeTransportWithVerifySSLFalse(t *testing.T) {
	opt := Opt{
		SSL: true,
	}

	transport, err := getTransport(&opt)
	if err != nil {
		t.Fatalf("MakeTransport() error = %v", err)
	}
	if transport.TLSClientConfig.InsecureSkipVerify != true {
		t.Fatalf("MakeTransport() TLSClientConfig.InsecureSkipVerify = %v, want %v", transport.TLSClientConfig.InsecureSkipVerify, true)
	}
}

// MakeTransport tests with VerifySSL true
func TestMakeTransportWithVerifySSLTrue(t *testing.T) {
	opt := Opt{
		SSL:       true,
		VerifySSL: true,
	}

	transport, err := getTransport(&opt)
	if err != nil {
		t.Fatalf("MakeTransport() error = %v", err)
	}
	if transport.TLSClientConfig.InsecureSkipVerify != false {
		t.Fatalf("MakeTransport() TLSClientConfig.InsecureSkipVerify = %v, want %v", transport.TLSClientConfig.InsecureSkipVerify, false)
	}
}

func TestCheckPublicAddress(t *testing.T) {
	tests := []struct {
		address string
		allowed bool
	}{
		{"8.8.8.8:443", true},
		{"[2606:4700:4700::1111]:443", true},
		{"[::ffff:8.8.8.8]:443", true},
		{"127.0.0.1:443", false},
		{"10.0.0.1:443", false},
		{"172.31.0.1:443", false},
		{"192.168.1.1:443", false},
		{"169.254.169.254:443", false},
		{"100.64.0.1:443", false},
		{"0.1.2.3:443", false},
		{"240.0.0.1:443", false},
		{"224.0.0.1:443", false},
		{"[::1]:443", false},
		{"[::]:443", false},
		{"[fc00::1]:443", false},
		{"[fe80::1]:443", false},
		{"[64:ff9b::1]:443", false},
		{"[fec0::1]:443", false},
		{"[::ffff:127.0.0.1]:443", false},
		{"[::ffff:10.0.0.1]:443", false},
		{"not-an-ip:443", false},
		{"invalid", false},
	}
	for _, tt := range tests {
		t.Run(tt.address, func(t *testing.T) {
			err := checkPublicAddress(context.Background(), "tcp", tt.address, nil)
			if tt.allowed && err != nil {
				t.Fatalf("checkPublicAddress(%q) error = %v, want nil", tt.address, err)
			}
			if !tt.allowed && err == nil {
				t.Fatalf("checkPublicAddress(%q) error = nil, want error", tt.address)
			}
		})
	}
}

func TestParanoidRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	host, port, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		t.Fatalf("SplitHostPort() error = %v", err)
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil {
		t.Fatalf("Atoi() error = %v", err)
	}

	for _, ip := range []string{host, "localhost"} {
		t.Run(ip, func(t *testing.T) {
			opt := Opt{Hostname: ip, IPAddress: ip, Port: portNumber, Expect: "HTTP/1.1 200", Timeout: 5 * time.Second}
			msg, code := opt.runRequest(context.Background(), opt.BuildClient())
			if code != OK {
				t.Fatalf("runRequest() code = %d, want %d; msg = %s", code, OK, msg)
			}

			opt.Paranoid = true
			msg, code = opt.runRequest(context.Background(), opt.BuildClient())
			if code != CRITICAL {
				t.Fatalf("runRequest() code = %d, want %d; msg = %s", code, CRITICAL, msg)
			}
			if !strings.Contains(msg, "paranoid mode: connection to non-public IP") {
				t.Fatalf("runRequest() msg = %q, want paranoid rejection", msg)
			}
		})
	}
}

func TestCheckAddressLocalInterface(t *testing.T) {
	// Globally routable addresses are still rejected when assigned to this host.
	local := map[netip.Addr]struct{}{
		netip.MustParseAddr("2001:db8::1"): {},
		netip.MustParseAddr("8.8.8.8"):     {},
	}
	for _, addr := range []string{"2001:db8::1", "8.8.8.8"} {
		err := checkAddress(netip.MustParseAddr(addr), local)
		if err == nil || !strings.Contains(err.Error(), "local interface IP") {
			t.Fatalf("checkAddress(%q) error = %v, want local interface IP error", addr, err)
		}
	}
	if err := checkAddress(netip.MustParseAddr("1.1.1.1"), local); err != nil {
		t.Fatalf("checkAddress(1.1.1.1) error = %v, want nil", err)
	}
}

func TestLoadLocalIPs(t *testing.T) {
	ips, err := loadLocalIPs()
	if err != nil {
		t.Fatalf("loadLocalIPs() error = %v", err)
	}
	if _, ok := ips[netip.MustParseAddr("127.0.0.1")]; !ok {
		t.Fatal("loadLocalIPs() does not contain 127.0.0.1")
	}
}

func TestCheckPublicAddressRejectsLocalInterfaceIP(t *testing.T) {
	orig := localIPs
	t.Cleanup(func() { localIPs = orig })
	localIPs = func() (map[netip.Addr]struct{}, error) {
		return map[netip.Addr]struct{}{
			netip.MustParseAddr("8.8.8.8"): {},
		}, nil
	}

	// Rejection happens before connecting, so nothing needs to be listening.
	opt := Opt{Hostname: "8.8.8.8", IPAddress: "8.8.8.8", Port: 443, Paranoid: true, Timeout: 5 * time.Second}
	msg, code := opt.runRequest(context.Background(), opt.BuildClient())
	if code != CRITICAL {
		t.Fatalf("runRequest() code = %d, want %d; msg = %s", code, CRITICAL, msg)
	}
	if !strings.Contains(msg, "local interface IP") {
		t.Fatalf("runRequest() msg = %q, want local interface IP rejection", msg)
	}
}

func TestCheckPublicAddressInterfaceListError(t *testing.T) {
	orig := localIPs
	t.Cleanup(func() { localIPs = orig })
	localIPs = func() (map[netip.Addr]struct{}, error) {
		return nil, errors.New("getifaddrs failed")
	}

	// Fail closed: do not connect when the interface addresses are unknown.
	err := checkPublicAddress(context.Background(), "tcp", "8.8.8.8:443", nil)
	if err == nil || !strings.Contains(err.Error(), "getifaddrs failed") {
		t.Fatalf("checkPublicAddress() error = %v, want interface list error", err)
	}
}
