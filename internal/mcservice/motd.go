package mcservice

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/liteldev/LeviLauncher/internal/httpx"
)

const (
	defaultBedrockPort    = "19132"
	maxNetherNetBodyBytes = 64 * 1024
	netherNetUserAgent    = "libhttpclient/1.0.0.0"
)

var (
	motdProbeTimeout     = 3 * time.Second
	netherNetHTTPStagger = 250 * time.Millisecond
	newMotdHTTPClient    = defaultMotdHTTPClient
)

// MotdBEInfo represents the server status information
type MotdBEInfo struct {
	Status         string `json:"status"`           // online/offline
	Host           string `json:"host"`             // Server Host
	Motd           string `json:"motd"`             // Motd message
	Agreement      int    `json:"agreement"`        // Protocol version
	Version        string `json:"version"`          // Game version
	Online         int    `json:"online"`           // Online players
	Max            int    `json:"max"`              // Max players
	LevelName      string `json:"level_name"`       // Level name
	GameMode       string `json:"gamemode"`         // Game mode
	ServerUniqueID string `json:"server_unique_id"` // Server Unique ID
	Delay          int64  `json:"delay"`            // Latency in ms
}

type motdTarget struct {
	raw             string
	udpAddr         string
	netherNetChains [][]string
}

type motdProbeResult struct {
	info       *MotdBEInfo
	hasDetails bool
	err        error
}

type netherNetStatusPayload struct {
	Name       *string           `json:"name"`
	Protocol   *netherNetInt     `json:"protocol"`
	Version    *string           `json:"version"`
	Level      *string           `json:"level"`
	Players    *netherNetInt     `json:"players"`
	MaxPlayers *netherNetInt     `json:"maxPlayers"`
	GameType   *netherNetGameTyp `json:"gameType"`
}

type netherNetInt int

func (n *netherNetInt) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return errors.New("null integer")
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		v, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil {
			return err
		}
		*n = netherNetInt(v)
		return nil
	}
	var v int
	if err := json.Unmarshal(trimmed, &v); err != nil {
		return err
	}
	*n = netherNetInt(v)
	return nil
}

type netherNetGameTyp string

func (g *netherNetGameTyp) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		s = strings.TrimSpace(s)
		if v, err := strconv.Atoi(s); err == nil {
			*g = netherNetGameTyp(netherNetGameModeName(v))
			return nil
		}
		*g = netherNetGameTyp(s)
		return nil
	}
	var v int
	if err := json.Unmarshal(trimmed, &v); err != nil {
		return err
	}
	*g = netherNetGameTyp(netherNetGameModeName(v))
	return nil
}

func netherNetGameModeName(gameType int) string {
	switch gameType {
	case 0:
		return "Survival"
	case 1:
		return "Creative"
	case 2:
		return "Adventure"
	case 5:
		return "Default"
	case 6:
		return "Spectator"
	default:
		return strconv.Itoa(gameType)
	}
}

func defaultMotdHTTPClient() *http.Client {
	return &http.Client{
		Transport: httpx.DefaultClient().Transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func isValidPort(port string) bool {
	if port == "" {
		return false
	}
	n, err := strconv.Atoi(port)
	return err == nil && n > 0 && n <= 65535
}

func formatURLHost(host string) string {
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		return "[" + host + "]"
	}
	return host
}

func parseMotdTarget(raw string) (motdTarget, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return motdTarget{}, false
	}

	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		u, err := url.Parse(trimmed)
		if err != nil || u.Hostname() == "" {
			return motdTarget{}, false
		}
		joinURL := *u
		if !strings.HasSuffix(strings.TrimRight(joinURL.Path, "/"), "/v1/join") {
			joinURL.Path = strings.TrimRight(joinURL.Path, "/") + "/v1/join"
		}
		return motdTarget{
			raw:             raw,
			netherNetChains: [][]string{{joinURL.String()}},
		}, true
	}

	var host, port string
	if h, p, err := net.SplitHostPort(trimmed); err == nil {
		host = strings.TrimSpace(h)
		port = strings.TrimSpace(p)
	} else if net.ParseIP(trimmed) != nil {
		host = trimmed
	} else if idx := strings.LastIndex(trimmed, ":"); idx > 0 && net.ParseIP(trimmed[:idx]) != nil && isValidPort(trimmed[idx+1:]) {
		host = trimmed[:idx]
		port = trimmed[idx+1:]
	} else if !strings.Contains(trimmed, ":") {
		host = trimmed
	} else {
		return motdTarget{
			raw:     raw,
			udpAddr: trimmed,
		}, true
	}

	if host == "" {
		return motdTarget{}, false
	}

	effectivePort := port
	if effectivePort == "" {
		effectivePort = defaultBedrockPort
	}
	hostPort := net.JoinHostPort(host, effectivePort)

	chains := [][]string{
		{
			"https://" + hostPort + "/v1/join",
			"http://" + hostPort + "/v1/join",
		},
	}
	if port == "" || port == defaultBedrockPort {
		hostOnly := formatURLHost(host)
		chains = append(chains, []string{
			"https://" + hostOnly + "/v1/join",
			"http://" + hostOnly + "/v1/join",
		})
	}

	return motdTarget{
		raw:             raw,
		udpAddr:         hostPort,
		netherNetChains: chains,
	}, true
}

func MotdBE(Host string) (*MotdBEInfo, error) {
	errorReturn := &MotdBEInfo{
		Status: "offline",
		Host:   Host,
	}

	target, ok := parseMotdTarget(Host)
	if !ok {
		return errorReturn, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), motdProbeTimeout)
	defer cancel()

	maxResults := 0
	if target.udpAddr != "" {
		maxResults++
	}
	for _, chain := range target.netherNetChains {
		maxResults += len(chain)
	}
	if maxResults == 0 {
		return errorReturn, nil
	}

	results := make(chan motdProbeResult, maxResults)
	var wg sync.WaitGroup

	if target.udpAddr != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- pingRakNet(ctx, target.udpAddr, target.raw)
		}()
	}

	if len(target.netherNetChains) > 0 {
		client := newMotdHTTPClient()
		for _, chain := range target.netherNetChains {
			wg.Add(1)
			go func(urls []string) {
				defer wg.Done()
				probeNetherNetChain(ctx, client, urls, target.raw, results)
			}(chain)
		}
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	var weakOnline *MotdBEInfo
	var firstErr error
	var dnsErr error

	for res := range results {
		if res.info != nil && res.info.Status == "online" {
			if res.hasDetails {
				cancel()
				return res.info, nil
			}
			if weakOnline == nil {
				weakOnline = res.info
			}
			continue
		}
		if res.err != nil {
			if firstErr == nil {
				firstErr = res.err
			}
			var dn *net.DNSError
			if dnsErr == nil && errors.As(res.err, &dn) {
				dnsErr = res.err
			}
		}
	}

	if weakOnline != nil {
		return weakOnline, nil
	}
	if dnsErr != nil {
		return errorReturn, dnsErr
	}
	return errorReturn, firstErr
}

func probeNetherNetChain(ctx context.Context, client *http.Client, urls []string, origHost string, results chan<- motdProbeResult) {
	if len(urls) == 0 {
		return
	}
	if len(urls) == 1 {
		results <- probeNetherNetURL(ctx, client, urls[0], origHost)
		return
	}

	httpsURL, httpURL := urls[0], urls[1]
	httpsCh := make(chan motdProbeResult, 1)
	go func() {
		httpsCh <- probeNetherNetURL(ctx, client, httpsURL, origHost)
	}()

	stagger := netherNetHTTPStagger
	if stagger <= 0 {
		stagger = time.Nanosecond
	}
	timer := time.NewTimer(stagger)
	defer timer.Stop()

	select {
	case res := <-httpsCh:
		results <- res
		if res.info != nil && res.info.Status == "online" && res.hasDetails {
			return
		}
		if ctx.Err() != nil {
			return
		}
		var dn *net.DNSError
		if res.err != nil && errors.As(res.err, &dn) {
			return
		}
		results <- probeNetherNetURL(ctx, client, httpURL, origHost)
	case <-timer.C:
		httpCh := make(chan motdProbeResult, 1)
		go func() {
			httpCh <- probeNetherNetURL(ctx, client, httpURL, origHost)
		}()
		for i := 0; i < 2; i++ {
			select {
			case res := <-httpsCh:
				results <- res
				httpsCh = nil
			case res := <-httpCh:
				results <- res
				httpCh = nil
			case <-ctx.Done():
				return
			}
		}
	case <-ctx.Done():
		return
	}
}

func probeNetherNetURL(ctx context.Context, client *http.Client, targetURL string, origHost string) motdProbeResult {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return motdProbeResult{err: err}
	}
	req.Close = true
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", netherNetUserAgent)

	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return motdProbeResult{err: err}
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
		return motdProbeResult{err: fmt.Errorf("nethernet %s: status %d", targetURL, resp.StatusCode)}
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxNetherNetBodyBytes+1))
	delay := time.Since(start).Milliseconds()
	if err != nil {
		return motdProbeResult{err: err}
	}
	if len(body) > maxNetherNetBodyBytes {
		return motdProbeResult{err: fmt.Errorf("nethernet %s: response too large", targetURL)}
	}

	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		if resp.StatusCode == http.StatusOK && isAllowedEmptyNetherNetContentType(resp.Header.Get("Content-Type")) {
			return motdProbeResult{
				info: &MotdBEInfo{
					Status: "online",
					Host:   origHost,
					Delay:  delay,
				},
				hasDetails: false,
			}
		}
		return motdProbeResult{err: fmt.Errorf("nethernet %s: empty response", targetURL)}
	}

	info, err := parseNetherNetStatus(trimmed, origHost, delay)
	if err != nil {
		return motdProbeResult{err: err}
	}
	return motdProbeResult{
		info:       info,
		hasDetails: true,
	}
}

func isAllowedEmptyNetherNetContentType(ct string) bool {
	ct = strings.TrimSpace(ct)
	if ct == "" {
		return true
	}
	mediaType, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return false
	}
	return mediaType == "application/json" || mediaType == "text/plain"
}

func parseNetherNetStatus(body []byte, origHost string, delay int64) (*MotdBEInfo, error) {
	var payload netherNetStatusPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	if payload.Name == nil || payload.Protocol == nil || payload.Version == nil || payload.Players == nil || payload.MaxPlayers == nil {
		return nil, errors.New("nethernet status missing required fields")
	}

	var levelName string
	if payload.Level != nil {
		levelName = *payload.Level
	}
	var gameMode string
	if payload.GameType != nil {
		gameMode = string(*payload.GameType)
	}

	return &MotdBEInfo{
		Status:    "online",
		Host:      origHost,
		Motd:      *payload.Name,
		Agreement: int(*payload.Protocol),
		Version:   *payload.Version,
		Online:    int(*payload.Players),
		Max:       int(*payload.MaxPlayers),
		LevelName: levelName,
		GameMode:  gameMode,
		Delay:     delay,
	}, nil
}

func pingRakNet(ctx context.Context, addr string, origHost string) motdProbeResult {
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "udp", addr)
	if err != nil {
		return motdProbeResult{err: err}
	}
	defer conn.Close()

	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	stopCancel := context.AfterFunc(ctx, func() {
		_ = conn.SetDeadline(time.Now())
	})
	defer stopCancel()

	packetID := []byte{0x01}
	clientSendTime := make([]byte, 8)
	binary.BigEndian.PutUint64(clientSendTime, uint64(time.Now().UnixMilli()))
	magic := []byte{0x00, 0xFF, 0xFF, 0x00, 0xFE, 0xFE, 0xFE, 0xFE, 0xFD, 0xFD, 0xFD, 0xFD}
	clientID := []byte{0x12, 0x34, 0x56, 0x78, 0x00}
	clientGUID := make([]byte, 8)
	binary.BigEndian.PutUint64(clientGUID, 0)

	sendData := make([]byte, 0, 1+8+len(magic)+len(clientID)+8)
	sendData = append(sendData, packetID...)
	sendData = append(sendData, clientSendTime...)
	sendData = append(sendData, magic...)
	sendData = append(sendData, clientID...)
	sendData = append(sendData, clientGUID...)

	start := time.Now()
	if _, err := conn.Write(sendData); err != nil {
		return motdProbeResult{err: err}
	}

	udpData := make([]byte, 2048)
	n, err := conn.Read(udpData)
	if err != nil {
		return motdProbeResult{err: err}
	}
	delay := time.Since(start).Milliseconds()

	udpData = udpData[:n]
	if len(udpData) < 33 {
		return motdProbeResult{}
	}

	serverInfo := udpData[33:]
	motdData := strings.Split(string(serverInfo), ";")
	if len(motdData) < 9 {
		return motdProbeResult{}
	}

	protocolVersionInt, _ := strconv.Atoi(motdData[2])
	playerCountInt, _ := strconv.Atoi(motdData[4])
	maxPlayerCountInt, _ := strconv.Atoi(motdData[5])

	return motdProbeResult{
		info: &MotdBEInfo{
			Status:         "online",
			Host:           origHost,
			Motd:           motdData[1],
			Agreement:      protocolVersionInt,
			Version:        motdData[3],
			Online:         playerCountInt,
			Max:            maxPlayerCountInt,
			LevelName:      motdData[7],
			GameMode:       motdData[8],
			ServerUniqueID: motdData[6],
			Delay:          delay,
		},
		hasDetails: true,
	}
}
