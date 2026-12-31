package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mohittambi/go-llm-gateway/internal/config"
	"github.com/mohittambi/go-llm-gateway/internal/server"
	"github.com/mohittambi/go-llm-gateway/internal/version"
)

// newTestServer starts a real HTTP server with default settings and debug logs.
func newTestServer(t *testing.T) (*server.Server, *httptest.Server, *safeBuffer) {
	t.Helper()

	configuration, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatalf("load default configuration: %v", err)
	}

	logs := &safeBuffer{}
	logger := slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	gatewayServer := server.New(configuration, logger)

	testServer := httptest.NewServer(gatewayServer.HTTP.Handler)
	t.Cleanup(testServer.Close)
	return gatewayServer, testServer, logs
}

// safeBuffer allows the test goroutine to read logs while handlers write them.
type safeBuffer struct {
	mutex  sync.Mutex
	buffer bytes.Buffer
}

func (b *safeBuffer) Write(content []byte) (int, error) {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return b.buffer.Write(content)
}

func (b *safeBuffer) String() string {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return b.buffer.String()
}

func TestHealthAndReadinessReflectServerState(t *testing.T) {
	testCases := []struct {
		name       string
		method     string
		path       string
		prepare    func(*server.Server)
		wantStatus int
		wantBody   string
	}{
		{name: "liveness works before readiness", method: http.MethodGet, path: "/healthz", wantStatus: http.StatusOK, wantBody: "ok"},
		{name: "readiness fails before startup completes", method: http.MethodGet, path: "/readyz", wantStatus: http.StatusServiceUnavailable, wantBody: "unavailable"},
		{
			name: "readiness succeeds when ready", method: http.MethodGet, path: "/readyz",
			prepare:    func(gatewayServer *server.Server) { gatewayServer.MarkReady() },
			wantStatus: http.StatusOK, wantBody: "ready",
		},
		{
			name: "readiness fails while draining", method: http.MethodGet, path: "/readyz",
			prepare: func(gatewayServer *server.Server) {
				gatewayServer.MarkReady()
				gatewayServer.MarkDraining()
			},
			wantStatus: http.StatusServiceUnavailable, wantBody: "unavailable",
		},
		{
			name: "liveness remains healthy while draining", method: http.MethodGet, path: "/healthz",
			prepare:    func(gatewayServer *server.Server) { gatewayServer.MarkDraining() },
			wantStatus: http.StatusOK, wantBody: "ok",
		},
		{name: "rejects unsupported method", method: http.MethodPost, path: "/healthz", wantStatus: http.StatusMethodNotAllowed},
		{name: "rejects unknown path", method: http.MethodGet, path: "/unknown", wantStatus: http.StatusNotFound},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			gatewayServer, testServer, _ := newTestServer(t)
			if testCase.prepare != nil {
				testCase.prepare(gatewayServer)
			}

			request, err := http.NewRequestWithContext(context.Background(), testCase.method, testServer.URL+testCase.path, nil)
			if err != nil {
				t.Fatalf("create request: %v", err)
			}
			response, err := testServer.Client().Do(request)
			if err != nil {
				t.Fatalf("send request: %v", err)
			}
			defer response.Body.Close()

			if response.StatusCode != testCase.wantStatus {
				t.Fatalf("status = %d, want %d", response.StatusCode, testCase.wantStatus)
			}
			if testCase.wantBody == "" {
				return
			}
			if contentType := response.Header.Get("Content-Type"); contentType != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", contentType)
			}

			var body struct {
				Status  string `json:"status"`
				Version string `json:"version"`
			}
			if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if body.Status != testCase.wantBody || body.Version != version.Version {
				t.Errorf("body = %+v, want status %q and version %q", body, testCase.wantBody, version.Version)
			}
		})
	}
}

func TestRequestIDIsPreservedOrGenerated(t *testing.T) {
	generatedIDPattern := regexp.MustCompile("^[0-9a-f]{32}$")

	testCases := []struct {
		name             string
		incomingID       string
		shouldPreserveID bool
	}{
		{name: "generates id when absent"},
		{name: "preserves safe caller id", incomingID: "client-42_trace.1", shouldPreserveID: true},
		{name: "preserves maximum length id", incomingID: strings.Repeat("a", 128), shouldPreserveID: true},
		{name: "replaces oversized id", incomingID: strings.Repeat("a", 129)},
		{name: "replaces id with spaces", incomingID: "not a safe id"},
		{name: "replaces id with punctuation", incomingID: "id<script>"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			_, testServer, logs := newTestServer(t)

			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, "/healthz?email=person@example.com", nil)
			if testCase.incomingID != "" {
				request.Header.Set(server.RequestIDHeader, testCase.incomingID)
			}
			testServer.Config.Handler.ServeHTTP(recorder, request)

			responseID := recorder.Header().Get(server.RequestIDHeader)
			if testCase.shouldPreserveID {
				if responseID != testCase.incomingID {
					t.Errorf("request id = %q, want %q", responseID, testCase.incomingID)
				}
			} else if !generatedIDPattern.MatchString(responseID) {
				t.Errorf("request id = %q, want 32 hexadecimal characters", responseID)
			}

			var entry map[string]any
			if err := json.Unmarshal([]byte(logs.String()), &entry); err != nil {
				t.Fatalf("decode access log %q: %v", logs.String(), err)
			}
			if entry["request_id"] != responseID {
				t.Errorf("logged request id = %v, want %q", entry["request_id"], responseID)
			}
			if entry["route"] != "GET /healthz" || entry["status"] != float64(http.StatusOK) {
				t.Errorf("unexpected access log: %v", entry)
			}
			if strings.Contains(logs.String(), "person@example.com") {
				t.Errorf("access log contains the query string: %s", logs.String())
			}
		})
	}
}

func TestAccessLogUsesSafeLabelsForUnknownRequests(t *testing.T) {
	testCases := []struct {
		name       string
		method     string
		path       string
		wantMethod string
		wantStatus int
	}{
		{name: "unknown path", method: http.MethodGet, path: "/users/person@example.com", wantMethod: "GET", wantStatus: http.StatusNotFound},
		{name: "unsupported method", method: "CUSTOM", path: "/healthz", wantMethod: "OTHER", wantStatus: http.StatusMethodNotAllowed},
		{name: "unavailable readiness", method: http.MethodGet, path: "/readyz", wantMethod: "GET", wantStatus: http.StatusServiceUnavailable},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			_, testServer, logs := newTestServer(t)
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(testCase.method, testCase.path, nil)
			testServer.Config.Handler.ServeHTTP(recorder, request)

			var entry map[string]any
			if err := json.Unmarshal([]byte(logs.String()), &entry); err != nil {
				t.Fatalf("decode access log %q: %v", logs.String(), err)
			}
			if entry["method"] != testCase.wantMethod || entry["status"] != float64(testCase.wantStatus) {
				t.Errorf("unexpected access log: %v", entry)
			}
			if strings.Contains(logs.String(), "person@example.com") {
				t.Errorf("access log contains the raw path: %s", logs.String())
			}
			if testCase.path != "/readyz" && entry["route"] != "unmatched" {
				t.Errorf("route = %v, want unmatched", entry["route"])
			}
		})
	}
}

func TestConcurrentRequestsReceiveDistinctIDs(t *testing.T) {
	gatewayServer, testServer, _ := newTestServer(t)
	const requestCount = 20

	requestIDs := make([]string, requestCount)
	var workers sync.WaitGroup
	for index := 0; index < requestCount; index++ {
		workers.Add(1)
		go func(requestIndex int) {
			defer workers.Done()
			gatewayServer.MarkReady()
			recorder := httptest.NewRecorder()
			testServer.Config.Handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/readyz", nil))
			if recorder.Code != http.StatusOK {
				t.Errorf("status = %d, want %d", recorder.Code, http.StatusOK)
			}
			requestIDs[requestIndex] = recorder.Header().Get(server.RequestIDHeader)
		}(index)
	}
	workers.Wait()

	seen := make(map[string]bool, requestCount)
	for _, requestID := range requestIDs {
		if requestID == "" || seen[requestID] {
			t.Errorf("missing or duplicate request id %q", requestID)
		}
		seen[requestID] = true
	}
}

func TestNewAppliesServerTimeouts(t *testing.T) {
	testCases := []struct {
		name                  string
		readTimeout           time.Duration
		wantReadHeaderTimeout time.Duration
	}{
		{name: "short read timeout also limits headers", readTimeout: 2 * time.Second, wantReadHeaderTimeout: 2 * time.Second},
		{name: "long read timeout keeps five second header limit", readTimeout: 10 * time.Second, wantReadHeaderTimeout: 5 * time.Second},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			configuration := config.Config{
				ListenAddr:   "127.0.0.1:0",
				ReadTimeout:  testCase.readTimeout,
				WriteTimeout: 30 * time.Second,
			}
			logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
			httpServer := server.New(configuration, logger).HTTP

			if httpServer.Addr != configuration.ListenAddr {
				t.Errorf("Addr = %q, want %q", httpServer.Addr, configuration.ListenAddr)
			}
			if httpServer.ReadTimeout != testCase.readTimeout || httpServer.ReadHeaderTimeout != testCase.wantReadHeaderTimeout {
				t.Errorf("read timeouts = (%s, %s), want (%s, %s)",
					httpServer.ReadTimeout, httpServer.ReadHeaderTimeout, testCase.readTimeout, testCase.wantReadHeaderTimeout)
			}
			if httpServer.WriteTimeout != configuration.WriteTimeout {
				t.Errorf("WriteTimeout = %s, want %s", httpServer.WriteTimeout, configuration.WriteTimeout)
			}
			if httpServer.IdleTimeout <= 0 || httpServer.MaxHeaderBytes <= 0 {
				t.Error("idle timeout and header limit must be positive")
			}
		})
	}
}
