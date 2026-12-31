// Package server provides the gateway's HTTP server, health endpoints, and middleware.
package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"
	"sync/atomic"
	"time"

	"github.com/mohittambi/go-llm-gateway/internal/config"
	"github.com/mohittambi/go-llm-gateway/internal/version"
)

const (
	// RequestIDHeader carries the identifier that correlates one request across logs.
	RequestIDHeader = "X-Request-ID"

	randomRequestIDBytes  = 16
	maxRequestIDLength    = 128
	maxHeaderBytes        = 1 << 20 // 1 MiB
	idleConnectionTimeout = 60 * time.Second
)

// Server owns the HTTP server and the readiness state shared by its handlers.
type Server struct {
	// HTTP is exposed so the entry point can serve and shut it down.
	HTTP *http.Server

	logger  *slog.Logger
	isReady atomic.Bool
}

// New builds a server from a validated configuration.
// The server starts as not ready; call MarkReady once its listener is open.
func New(configuration config.Config, logger *slog.Logger) *Server {
	gatewayServer := &Server{logger: logger}

	routes := http.NewServeMux()
	routes.HandleFunc("GET /healthz", gatewayServer.handleHealth)
	routes.HandleFunc("GET /readyz", gatewayServer.handleReadiness)

	// ReadTimeout includes reading headers, but a separate header limit
	// stops slow-header clients sooner without limiting clients that upload a body.
	readHeaderTimeout := configuration.ReadTimeout
	if readHeaderTimeout > 5*time.Second {
		readHeaderTimeout = 5 * time.Second
	}

	gatewayServer.HTTP = &http.Server{
		Addr:              configuration.ListenAddr,
		Handler:           gatewayServer.withRequestID(gatewayServer.withAccessLog(gatewayServer.withPanicRecovery(routes))),
		ReadTimeout:       configuration.ReadTimeout,
		ReadHeaderTimeout: readHeaderTimeout,
		WriteTimeout:      configuration.WriteTimeout,
		IdleTimeout:       idleConnectionTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		// Route net/http's own errors, such as failed TLS handshakes, into the
		// same JSON stream as the rest of the application.
		ErrorLog: slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}
	return gatewayServer
}

// MarkReady tells load balancers that this instance can accept traffic.
func (s *Server) MarkReady() {
	s.isReady.Store(true)
}

// MarkDraining makes readiness fail so load balancers stop sending new requests.
func (s *Server) MarkDraining() {
	s.isReady.Store(false)
}

// statusResponse is the JSON body of both health endpoints.
type statusResponse struct {
	Status  string `json:"status"`
	Version string `json:"version"`
}

// handleHealth reports that the process can answer HTTP requests.
// It deliberately checks no external dependency: restarting the gateway would
// not fix an outage in Redis or a model provider, and would only remove capacity.
func (s *Server) handleHealth(response http.ResponseWriter, request *http.Request) {
	s.writeJSON(request.Context(), response, http.StatusOK, statusResponse{
		Status:  "ok",
		Version: version.Version,
	})
}

// handleReadiness reports whether the instance should receive traffic.
func (s *Server) handleReadiness(response http.ResponseWriter, request *http.Request) {
	if !s.isReady.Load() {
		s.writeJSON(request.Context(), response, http.StatusServiceUnavailable, statusResponse{
			Status:  "unavailable",
			Version: version.Version,
		})
		return
	}
	s.writeJSON(request.Context(), response, http.StatusOK, statusResponse{
		Status:  "ready",
		Version: version.Version,
	})
}

// writeJSON sends a response that proxies must not cache, because health state changes.
func (s *Server) writeJSON(ctx context.Context, response http.ResponseWriter, statusCode int, body any) {
	encodedBody, err := json.Marshal(body)
	if err != nil {
		s.logger.ErrorContext(ctx, "encode response failed", "request_id", RequestIDFromContext(ctx), "error", err.Error())
		http.Error(response, "internal server error", http.StatusInternalServerError)
		return
	}

	response.Header().Set("Content-Type", "application/json")
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("X-Content-Type-Options", "nosniff")
	response.WriteHeader(statusCode)

	encodedBody = append(encodedBody, '\n')
	if _, err := response.Write(encodedBody); err != nil {
		// The status line is already sent, so the client has most likely gone away.
		// Debug level avoids flooding logs when clients disconnect normally.
		s.logger.DebugContext(ctx, "write response failed", "request_id", RequestIDFromContext(ctx), "error", err.Error())
	}
}

// requestIDContextKey is a private type so other packages cannot overwrite the value.
type requestIDContextKey struct{}

// RequestIDFromContext returns the request identifier stored in ctx, or an
// empty string if the context did not pass through the request-ID middleware.
func RequestIDFromContext(ctx context.Context) string {
	requestID, _ := ctx.Value(requestIDContextKey{}).(string)
	return requestID
}

// withRequestID assigns every request a correlation identifier.
func (s *Server) withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		requestID := request.Header.Get(RequestIDHeader)

		// Reuse a caller's ID to connect logs across services, but only if it is
		// short and contains safe characters. Otherwise replace it so a client
		// cannot inject misleading text or oversized values into the logs.
		if !isValidRequestID(requestID) {
			generatedID, err := generateRequestID()
			if err != nil {
				s.logger.ErrorContext(request.Context(), "generate request id failed", "error", err.Error())
				http.Error(response, "internal server error", http.StatusInternalServerError)
				return
			}
			requestID = generatedID
		}

		response.Header().Set(RequestIDHeader, requestID)
		ctx := context.WithValue(request.Context(), requestIDContextKey{}, requestID)
		next.ServeHTTP(response, request.WithContext(ctx))
	})
}

// generateRequestID returns 128 random bits as hexadecimal text.
func generateRequestID() (string, error) {
	randomBytes := make([]byte, randomRequestIDBytes)
	if _, err := rand.Read(randomBytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(randomBytes), nil
}

// isValidRequestID allows ASCII letters, digits, and a few common separators.
func isValidRequestID(requestID string) bool {
	if len(requestID) == 0 || len(requestID) > maxRequestIDLength {
		return false
	}
	for index := 0; index < len(requestID); index++ {
		character := requestID[index]
		isLetter := (character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z')
		isDigit := character >= '0' && character <= '9'
		isSeparator := character == '-' || character == '_' || character == '.'
		if !isLetter && !isDigit && !isSeparator {
			return false
		}
	}
	return true
}

// responseRecorder captures the status and size for the access log.
type responseRecorder struct {
	http.ResponseWriter
	statusCode    int
	responseBytes int
}

// WriteHeader records the final status. Informational responses such as
// 100 Continue may precede the final status and are forwarded unchanged.
func (r *responseRecorder) WriteHeader(statusCode int) {
	if statusCode >= 100 && statusCode < 200 && statusCode != http.StatusSwitchingProtocols {
		r.ResponseWriter.WriteHeader(statusCode)
		return
	}
	// net/http ignores a second final status; keep the first one for the log too.
	if r.statusCode != 0 {
		return
	}
	r.statusCode = statusCode
	r.ResponseWriter.WriteHeader(statusCode)
}

// Write records an implicit 200 when the handler writes a body directly.
func (r *responseRecorder) Write(body []byte) (int, error) {
	if r.statusCode == 0 {
		r.WriteHeader(http.StatusOK)
	}
	writtenBytes, err := r.ResponseWriter.Write(body)
	r.responseBytes += writtenBytes
	return writtenBytes, err
}

// Unwrap lets http.ResponseController reach the underlying writer, which
// streaming responses will need to flush Server-Sent Events.
func (r *responseRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

// withAccessLog writes one structured log entry after each request.
func (s *Server) withAccessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		startedAt := time.Now()
		recorder := &responseRecorder{ResponseWriter: response}

		next.ServeHTTP(recorder, request)

		statusCode := recorder.statusCode
		if statusCode == 0 {
			// A handler that writes nothing causes net/http to send 200.
			statusCode = http.StatusOK
		}

		level := slog.LevelInfo
		if statusCode >= http.StatusInternalServerError {
			level = slog.LevelError
		} else if statusCode >= http.StatusBadRequest {
			level = slog.LevelWarn
		} else if request.Pattern == "GET /healthz" || request.Pattern == "GET /readyz" {
			// Probes arrive every few seconds. Logging successful probes at debug
			// keeps them from drowning out application traffic.
			level = slog.LevelDebug
		}

		// Log the matched route, never the raw path or query string, because
		// clients sometimes put personal data or tokens in URLs.
		route := request.Pattern
		if route == "" {
			route = "unmatched"
		}

		duration := time.Since(startedAt)
		durationMs := float64(duration) / float64(time.Millisecond)
		s.logger.Log(request.Context(), level, "http request",
			"request_id", RequestIDFromContext(request.Context()),
			"method", safeMethod(request.Method),
			"route", route,
			"status", statusCode,
			"response_bytes", recorder.responseBytes,
			"duration_ms", durationMs,
		)
	})
}

// safeMethod keeps arbitrary client-supplied methods out of the logs.
func safeMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return method
	default:
		return "OTHER"
	}
}

// withPanicRecovery turns a handler panic into a logged 500 response.
// It sits inside the access log so the failed request is still recorded.
func (s *Server) withPanicRecovery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}

			// net/http uses this sentinel to abort a response on purpose.
			if panicError, isError := recovered.(error); isError && errors.Is(panicError, http.ErrAbortHandler) {
				panic(recovered)
			}

			// The panic value itself may contain request data, so log only its
			// location in the code.
			s.logger.ErrorContext(request.Context(), "http handler panic",
				"request_id", RequestIDFromContext(request.Context()),
				"stack", string(debug.Stack()),
			)

			if recorder, isRecorder := response.(*responseRecorder); isRecorder && recorder.statusCode != 0 {
				// Part of the response is already sent. Aborting the connection
				// tells the client that the response is incomplete.
				panic(http.ErrAbortHandler)
			}
			s.writeJSON(request.Context(), response, http.StatusInternalServerError, map[string]string{
				"error": "internal server error",
			})
		}()

		next.ServeHTTP(response, request)
	})
}
