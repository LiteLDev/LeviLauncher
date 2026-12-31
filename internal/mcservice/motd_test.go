package mcservice

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func withMotdTestSeams(t *testing.T, client *http.Client, timeout, stagger time.Duration) {
	t.Helper()
	origClient := newMotdHTTPClient
	origTimeout := motdProbeTimeout
	origStagger := netherNetHTTPStagger
	if client != nil {
		newMotdHTTPClient = func() *http.Client { return client }
	}
	if timeout > 0 {
		motdProbeTimeout = timeout
	}
	if stagger > 0 {
		netherNetHTTPStagger = stagger
	}
	t.Cleanup(func() {
		newMotdHTTPClient = origClient
		motdProbeTimeout = origTimeout
		netherNetHTTPStagger = origStagger
	})
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func startFakeRakNetServer(t *testing.T, payload string) (*net.UDPConn, string) {
	t.Helper()
	pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("listen udp: %v", err)
	}
	t.Cleanup(func() { _ = pc.Close() })

	go func() {
		buf := make([]byte, 2048)
		for {
			n, addr, err := pc.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if n < 1 || buf[0] != 0x01 {
				continue
			}
			resp := make([]byte, 35+len(payload))
			resp[0] = 0x1c
			binary.BigEndian.PutUint64(resp[1:9], uint64(time.Now().UnixMilli()))
			binary.BigEndian.PutUint64(resp[9:17], 123456789)
			copy(resp[17:33], []byte{0x00, 0xFF, 0xFF, 0x00, 0xFE, 0xFE, 0xFE, 0xFE, 0xFD, 0xFD, 0xFD, 0xFD, 0x12, 0x34, 0x56, 0x78})
			binary.BigEndian.PutUint16(resp[33:35], uint16(len(payload)))
			copy(resp[35:], payload)
			_, _ = pc.WriteToUDP(resp, addr)
		}
	}()

	return pc, pc.LocalAddr().String()
}

func TestParseMotdTarget(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantOK     bool
		wantUDP    string
		wantChains [][]string
	}{
		{
			name:   "empty",
			input:  "   ",
			wantOK: false,
		},
		{
			name:    "default port 19132 includes standard web fallback",
			input:   "1.1.1.1:19132",
			wantOK:  true,
			wantUDP: "1.1.1.1:19132",
			wantChains: [][]string{
				{"https://1.1.1.1:19132/v1/join", "http://1.1.1.1:19132/v1/join"},
				{"https://1.1.1.1/v1/join", "http://1.1.1.1/v1/join"},
			},
		},
		{
			name:    "omitted port defaults to 19132 with web fallback",
			input:   "play.example.com",
			wantOK:  true,
			wantUDP: "play.example.com:19132",
			wantChains: [][]string{
				{"https://play.example.com:19132/v1/join", "http://play.example.com:19132/v1/join"},
				{"https://play.example.com/v1/join", "http://play.example.com/v1/join"},
			},
		},
		{
			name:    "custom port probes only that port",
			input:   "play.example.com:19133",
			wantOK:  true,
			wantUDP: "play.example.com:19133",
			wantChains: [][]string{
				{"https://play.example.com:19133/v1/join", "http://play.example.com:19133/v1/join"},
			},
		},
		{
			name:    "bracketed ipv6",
			input:   "[::1]:19132",
			wantOK:  true,
			wantUDP: "[::1]:19132",
			wantChains: [][]string{
				{"https://[::1]:19132/v1/join", "http://[::1]:19132/v1/join"},
				{"https://[::1]/v1/join", "http://[::1]/v1/join"},
			},
		},
		{
			name:    "unbracketed ipv6 with port",
			input:   "::1:19133",
			wantOK:  true,
			wantUDP: "[::1]:19133",
			wantChains: [][]string{
				{"https://[::1]:19133/v1/join", "http://[::1]:19133/v1/join"},
			},
		},
		{
			name:    "explicit https url",
			input:   "https://play.example.com:19132",
			wantOK:  true,
			wantUDP: "",
			wantChains: [][]string{
				{"https://play.example.com:19132/v1/join"},
			},
		},
		{
			name:    "explicit url already ending with v1/join",
			input:   "http://1.1.1.1:19132/v1/join",
			wantOK:  true,
			wantUDP: "",
			wantChains: [][]string{
				{"http://1.1.1.1:19132/v1/join"},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseMotdTarget(tc.input)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}
			if !ok {
				return
			}
			if got.udpAddr != tc.wantUDP {
				t.Fatalf("udpAddr = %q, want %q", got.udpAddr, tc.wantUDP)
			}
			if len(got.netherNetChains) != len(tc.wantChains) {
				t.Fatalf("chains = %v, want %v", got.netherNetChains, tc.wantChains)
			}
			for i := range tc.wantChains {
				if len(got.netherNetChains[i]) != len(tc.wantChains[i]) {
					t.Fatalf("chain[%d] = %v, want %v", i, got.netherNetChains[i], tc.wantChains[i])
				}
				for j := range tc.wantChains[i] {
					if got.netherNetChains[i][j] != tc.wantChains[i][j] {
						t.Fatalf("chain[%d][%d] = %q, want %q", i, j, got.netherNetChains[i][j], tc.wantChains[i][j])
					}
				}
			}
		})
	}
}

func TestMotdBENetherNetHTTP(t *testing.T) {
	var gotPath, gotUA, gotAccept string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotUA = r.Header.Get("User-Agent")
		gotAccept = r.Header.Get("Accept")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"§aNetherNet Server","protocol":2225,"version":"1.26.60","level":"Bedrock level","players":7,"maxPlayers":20,"gameType":0}`))
	}))
	defer srv.Close()

	client := srv.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	withMotdTestSeams(t, client, 2*time.Second, 50*time.Millisecond)

	addr := srv.Listener.Addr().String()
	info, err := MotdBE(addr)
	if err != nil {
		t.Fatalf("MotdBE(%q) error: %v", addr, err)
	}
	if info.Status != "online" {
		t.Fatalf("Status = %q, want online", info.Status)
	}
	if info.Host != addr || info.Motd != "§aNetherNet Server" || info.Agreement != 2225 ||
		info.Version != "1.26.60" || info.Online != 7 || info.Max != 20 ||
		info.LevelName != "Bedrock level" || info.GameMode != "Survival" {
		t.Fatalf("unexpected MotdBEInfo: %+v", info)
	}
	if gotPath != "/v1/join" {
		t.Fatalf("request path = %q, want /v1/join", gotPath)
	}
	if gotUA != netherNetUserAgent {
		t.Fatalf("User-Agent = %q, want %q", gotUA, netherNetUserAgent)
	}
	if gotAccept != "application/json" {
		t.Fatalf("Accept = %q, want application/json", gotAccept)
	}
}

func TestMotdBENetherNetHTTPSPreferred(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/join" {
			http.NotFound(w, r)
			return
		}
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"TLS Server","protocol":2193,"version":"1.26.51","level":"Main","players":2,"maxPlayers":10,"gameType":1}`))
	}))
	defer srv.Close()

	client := srv.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	withMotdTestSeams(t, client, 2*time.Second, 200*time.Millisecond)

	addr := srv.Listener.Addr().String()
	info, err := MotdBE(addr)
	if err != nil {
		t.Fatalf("MotdBE(%q) error: %v", addr, err)
	}
	if info.Status != "online" || info.Motd != "TLS Server" || info.GameMode != "Creative" || info.Agreement != 2193 {
		t.Fatalf("unexpected MotdBEInfo: %+v", info)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits = %d, want 1", hits.Load())
	}
}

func TestMotdBENetherNetStaggerOnHangingHTTPS(t *testing.T) {
	var httpCalled atomic.Bool
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Scheme == "https" {
				<-req.Context().Done()
				return nil, req.Context().Err()
			}
			httpCalled.Store(true)
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"name":"Staggered HTTP","protocol":2225,"version":"1.26.60","players":1,"maxPlayers":5,"gameType":2}`)),
				Request:    req,
			}, nil
		}),
	}
	withMotdTestSeams(t, client, 2*time.Second, 30*time.Millisecond)

	// Allocate an unused local port so RakNet UDP gets no answer.
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	start := time.Now()
	info, err := MotdBE(addr)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("MotdBE error: %v", err)
	}
	if !httpCalled.Load() {
		t.Fatal("expected HTTP fallback to be called")
	}
	if info.Status != "online" || info.Motd != "Staggered HTTP" || info.GameMode != "Adventure" {
		t.Fatalf("unexpected info: %+v", info)
	}
	if elapsed > time.Second {
		t.Fatalf("took %v, expected staggered fallback well under 1s", elapsed)
	}
}

func TestMotdBENetherNetEmptyBodyFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client := srv.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	withMotdTestSeams(t, client, 250*time.Millisecond, 20*time.Millisecond)

	addr := srv.Listener.Addr().String()
	info, err := MotdBE(addr)
	if err != nil {
		t.Fatalf("MotdBE error: %v", err)
	}
	if info.Status != "online" || info.Host != addr || info.Version != "" || info.Motd != "" {
		t.Fatalf("unexpected info for empty-body 200 OK: %+v", info)
	}
}

func TestMotdBENetherNetRejectsNonNetherNetResponses(t *testing.T) {
	cases := []struct {
		name        string
		statusCode  int
		contentType string
		body        string
		location    string
	}{
		{name: "html 200", statusCode: http.StatusOK, contentType: "text/html", body: "<html><body>Hello</body></html>"},
		{name: "unrelated json", statusCode: http.StatusOK, contentType: "application/json", body: `{"ok":true,"message":"not minecraft"}`},
		{name: "missing required fields", statusCode: http.StatusOK, contentType: "application/json", body: `{"name":"Only Name"}`},
		{name: "404 not found", statusCode: http.StatusNotFound, contentType: "text/plain", body: "not found"},
		{name: "redirect blocked", statusCode: http.StatusMovedPermanently, location: "/other"},
		{name: "204 empty no content", statusCode: http.StatusNoContent},
		{name: "oversized body", statusCode: http.StatusOK, contentType: "application/json", body: string(bytes.Repeat([]byte("a"), maxNetherNetBodyBytes+10))},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.location != "" {
					w.Header().Set("Location", tc.location)
				}
				if tc.contentType != "" {
					w.Header().Set("Content-Type", tc.contentType)
				}
				w.WriteHeader(tc.statusCode)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			client := srv.Client()
			client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
			withMotdTestSeams(t, client, 200*time.Millisecond, 20*time.Millisecond)

			info, _ := MotdBE(srv.Listener.Addr().String())
			if info.Status != "offline" {
				t.Fatalf("Status = %q, want offline (info=%+v)", info.Status, info)
			}
		})
	}
}

func TestMotdBERakNetStillWorks(t *testing.T) {
	_, addr := startFakeRakNetServer(t, "MCPE;RakNet Classic;766;1.21.50;12;100;999888777;SurvivalWorld;Survival;1;19132;19133;")

	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return nil, errors.New("connection refused")
		}),
	}
	withMotdTestSeams(t, client, 2*time.Second, 20*time.Millisecond)

	info, err := MotdBE(addr)
	if err != nil {
		t.Fatalf("MotdBE(%q) error: %v", addr, err)
	}
	if info.Status != "online" || info.Motd != "RakNet Classic" || info.Agreement != 766 ||
		info.Version != "1.21.50" || info.Online != 12 || info.Max != 100 ||
		info.LevelName != "SurvivalWorld" || info.GameMode != "Survival" || info.ServerUniqueID != "999888777" {
		t.Fatalf("unexpected RakNet info: %+v", info)
	}
}

func TestMotdBERakNetBeatsEmptyNetherNet(t *testing.T) {
	_, addr := startFakeRakNetServer(t, "MCPE;Rich RakNet;766;1.21.50;3;20;42;World;Creative;1;19132;19133;")

	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{},
				Body:       io.NopCloser(strings.NewReader("")),
				Request:    req,
			}, nil
		}),
	}
	withMotdTestSeams(t, client, 2*time.Second, 20*time.Millisecond)

	info, err := MotdBE(addr)
	if err != nil {
		t.Fatalf("MotdBE error: %v", err)
	}
	if info.Status != "online" || info.Motd != "Rich RakNet" || info.Version != "1.21.50" {
		t.Fatalf("expected detailed RakNet result over empty NetherNet body, got %+v", info)
	}
}

func TestMotdBEDNSErrorPreserved(t *testing.T) {
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return nil, &net.DNSError{Err: "no such host", Name: req.URL.Hostname()}
		}),
	}
	withMotdTestSeams(t, client, 250*time.Millisecond, 20*time.Millisecond)

	info, err := MotdBE("https://nonexistent.invalid:19132")
	if info.Status != "offline" {
		t.Fatalf("Status = %q, want offline", info.Status)
	}
	var dnsErr *net.DNSError
	if !errors.As(err, &dnsErr) {
		t.Fatalf("expected *net.DNSError, got %T (%v)", err, err)
	}
}

func TestParseNetherNetStatusVariants(t *testing.T) {
	// String protocol/counts and optional fields omitted.
	info, err := parseNetherNetStatus(
		[]byte(`{"name":"Minimal","protocol":"2225","version":"1.26.60","players":"0","maxPlayers":"10"}`),
		"1.1.1.1:19132",
		15,
	)
	if err != nil {
		t.Fatalf("parseNetherNetStatus error: %v", err)
	}
	if info.Motd != "Minimal" || info.Agreement != 2225 || info.Online != 0 || info.Max != 10 || info.LevelName != "" || info.GameMode != "" || info.Delay != 15 {
		t.Fatalf("unexpected info: %+v", info)
	}

	// Spectator and Default game types.
	for gt, want := range map[string]string{
		`0`:          "Survival",
		`1`:          "Creative",
		`2`:          "Adventure",
		`5`:          "Default",
		`6`:          "Spectator",
		`"Creative"`: "Creative",
		`"2"`:        "Adventure",
	} {
		raw := `{"name":"G","protocol":2225,"version":"1.26.60","players":1,"maxPlayers":10,"gameType":` + gt + `}`
		got, err := parseNetherNetStatus([]byte(raw), "h", 1)
		if err != nil {
			t.Fatalf("gameType %s error: %v", gt, err)
		}
		if got.GameMode != want {
			t.Fatalf("gameType %s -> %q, want %q", gt, got.GameMode, want)
		}
	}
}
