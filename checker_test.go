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

	"github.com/monitoring-forge/egressguard"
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
	tripper, err := opt.MakeTransport()
	if err != nil {
		return nil, err
	}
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
			client, err := opt.BuildClient()
			if err != nil {
				t.Fatalf("BuildClient() error = %v", err)
			}
			msg, code := opt.runRequest(context.Background(), client)
			if code != OK {
				t.Fatalf("runRequest() code = %d, want %d; msg = %s", code, OK, msg)
			}

			opt.Paranoid = true
			client, err = opt.BuildClient()
			if err != nil {
				t.Fatalf("BuildClient() error = %v", err)
			}
			msg, code = opt.runRequest(context.Background(), client)
			if code != CRITICAL {
				t.Fatalf("runRequest() code = %d, want %d; msg = %s", code, CRITICAL, msg)
			}
			if !strings.Contains(msg, egressguard.ErrBlocked.Error()) {
				t.Fatalf("runRequest() msg = %q, want paranoid rejection", msg)
			}
		})
	}
}

func TestParanoidChecksIPAddress(t *testing.T) {
	opt := Opt{Hostname: "example.com", IPAddress: "192.0.2.1", Port: 80, Paranoid: true, Timeout: time.Second}
	transport, err := getTransport(&opt)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := transport.DialContext(context.Background(), "tcp", "example.com:80")
	if conn != nil {
		conn.Close()
	}
	if !errors.Is(err, egressguard.ErrBlocked) {
		t.Fatalf("DialContext() error = %v, want ErrBlocked", err)
	}
}

func TestParanoidRejectsInterfaceAddress(t *testing.T) {
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	defaultGuard, err := egressguard.New()
	if err != nil {
		t.Fatal(err)
	}
	for _, address := range addresses {
		prefix, err := netip.ParsePrefix(address.String())
		if err != nil || !prefix.Addr().Unmap().Is4() {
			continue
		}
		ip := prefix.Addr().Unmap().String()
		if defaultGuard.ControlContext(context.Background(), "tcp4", net.JoinHostPort(ip, "80"), nil) != nil {
			continue
		}
		opt := Opt{IPAddress: ip, Port: 80, Paranoid: true, Timeout: time.Second}
		transport, err := getTransport(&opt)
		if err != nil {
			t.Fatal(err)
		}
		conn, err := transport.DialContext(context.Background(), "tcp", "ignored:80")
		if conn != nil {
			conn.Close()
		}
		if !errors.Is(err, egressguard.ErrBlocked) {
			t.Fatalf("DialContext(%s) error = %v, want ErrBlocked", ip, err)
		}
		return
	}
	t.Skip("no public IPv4 interface address available")
}
