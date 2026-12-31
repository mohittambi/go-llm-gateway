package config_test

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/mohittambi/go-llm-gateway/internal/config"
)

// lookupFromMap isolates each test from the developer's actual environment.
func lookupFromMap(environment map[string]string) config.LookupEnv {
	return func(name string) (string, bool) {
		value, isSet := environment[name]
		return value, isSet
	}
}

func TestLoadFromReturnsValidConfiguration(t *testing.T) {
	defaults := config.Config{
		ListenAddr:          ":8080",
		ReadTimeout:         10 * time.Second,
		WriteTimeout:        60 * time.Second,
		ShutdownGracePeriod: 15 * time.Second,
		LogLevel:            slog.LevelInfo,
	}

	custom := config.Config{
		ListenAddr:          "127.0.0.1:9090",
		ReadTimeout:         3 * time.Second,
		WriteTimeout:        2 * time.Minute,
		ShutdownGracePeriod: 500 * time.Millisecond,
		LogLevel:            slog.LevelDebug,
	}

	ipv6 := defaults
	ipv6.ListenAddr = "[::1]:0"
	ipv6.LogLevel = slog.LevelWarn

	upperBounds := config.Config{
		ListenAddr:          ":65535",
		ReadTimeout:         5 * time.Minute,
		WriteTimeout:        30 * time.Minute,
		ShutdownGracePeriod: 10 * time.Minute,
		LogLevel:            slog.LevelError,
	}

	testCases := []struct {
		name        string
		environment map[string]string
		want        config.Config
	}{
		{name: "uses defaults when nothing is set", environment: map[string]string{}, want: defaults},
		{
			name: "uses supplied overrides",
			environment: map[string]string{
				"LISTEN_ADDR":           "127.0.0.1:9090",
				"READ_TIMEOUT":          "3s",
				"WRITE_TIMEOUT":         "2m",
				"SHUTDOWN_GRACE_PERIOD": "500ms",
				"LOG_LEVEL":             "debug",
			},
			want: custom,
		},
		{
			name:        "accepts ipv6 address and uppercase log level",
			environment: map[string]string{"LISTEN_ADDR": "[::1]:0", "LOG_LEVEL": "WARN"},
			want:        ipv6,
		},
		{
			name: "accepts maximum allowed values",
			environment: map[string]string{
				"LISTEN_ADDR":           ":65535",
				"READ_TIMEOUT":          "5m",
				"WRITE_TIMEOUT":         "30m",
				"SHUTDOWN_GRACE_PERIOD": "10m",
				"LOG_LEVEL":             "error",
			},
			want: upperBounds,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			got, err := config.LoadFrom(lookupFromMap(testCase.environment))
			if err != nil {
				t.Fatalf("LoadFrom returned unexpected error: %v", err)
			}
			if got != testCase.want {
				t.Errorf("LoadFrom = %+v, want %+v", got, testCase.want)
			}
		})
	}
}

func TestLoadFromRejectsInvalidConfiguration(t *testing.T) {
	testCases := []struct {
		name        string
		environment map[string]string
		wantErrors  []string
	}{
		{name: "address without port", environment: map[string]string{"LISTEN_ADDR": "localhost"}, wantErrors: []string{"LISTEN_ADDR"}},
		{name: "empty address", environment: map[string]string{"LISTEN_ADDR": ""}, wantErrors: []string{"LISTEN_ADDR"}},
		{name: "empty port", environment: map[string]string{"LISTEN_ADDR": "localhost:"}, wantErrors: []string{"LISTEN_ADDR port"}},
		{name: "named port", environment: map[string]string{"LISTEN_ADDR": ":http"}, wantErrors: []string{"LISTEN_ADDR port"}},
		{name: "signed port", environment: map[string]string{"LISTEN_ADDR": ":+80"}, wantErrors: []string{"LISTEN_ADDR port"}},
		{name: "port above range", environment: map[string]string{"LISTEN_ADDR": ":65536"}, wantErrors: []string{"LISTEN_ADDR port"}},
		{name: "duration without unit", environment: map[string]string{"READ_TIMEOUT": "10"}, wantErrors: []string{"READ_TIMEOUT"}},
		{name: "empty duration", environment: map[string]string{"WRITE_TIMEOUT": ""}, wantErrors: []string{"WRITE_TIMEOUT"}},
		{name: "zero duration", environment: map[string]string{"READ_TIMEOUT": "0s"}, wantErrors: []string{"READ_TIMEOUT"}},
		{name: "negative duration", environment: map[string]string{"SHUTDOWN_GRACE_PERIOD": "-1s"}, wantErrors: []string{"SHUTDOWN_GRACE_PERIOD"}},
		{name: "read timeout above range", environment: map[string]string{"READ_TIMEOUT": "6m"}, wantErrors: []string{"READ_TIMEOUT"}},
		{name: "write timeout above range", environment: map[string]string{"WRITE_TIMEOUT": "31m"}, wantErrors: []string{"WRITE_TIMEOUT"}},
		{name: "shutdown period above range", environment: map[string]string{"SHUTDOWN_GRACE_PERIOD": "11m"}, wantErrors: []string{"SHUTDOWN_GRACE_PERIOD"}},
		{name: "unknown log level", environment: map[string]string{"LOG_LEVEL": "verbose"}, wantErrors: []string{"LOG_LEVEL"}},
		{
			name:        "reports all invalid settings together",
			environment: map[string]string{"LISTEN_ADDR": "bad", "READ_TIMEOUT": "bad", "LOG_LEVEL": "bad"},
			wantErrors:  []string{"LISTEN_ADDR", "READ_TIMEOUT", "LOG_LEVEL"},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			got, err := config.LoadFrom(lookupFromMap(testCase.environment))
			if err == nil {
				t.Fatalf("LoadFrom succeeded with %+v, want an error", got)
			}
			for _, wantError := range testCase.wantErrors {
				if !strings.Contains(err.Error(), wantError) {
					t.Errorf("error %q does not mention %s", err, wantError)
				}
			}
			if got != (config.Config{}) {
				t.Errorf("LoadFrom returned a partial configuration on error: %+v", got)
			}
		})
	}
}

func TestLoadFromDoesNotEchoMalformedValues(t *testing.T) {
	const misplacedSecret = "fictitious-secret-value"
	_, err := config.LoadFrom(lookupFromMap(map[string]string{"READ_TIMEOUT": misplacedSecret}))
	if err == nil {
		t.Fatal("LoadFrom accepted a malformed duration")
	}
	if strings.Contains(err.Error(), misplacedSecret) {
		t.Errorf("error exposes the rejected value: %v", err)
	}
}

func TestLoadReadsProcessEnvironment(t *testing.T) {
	// t.Setenv restores the original environment after the test. This test
	// cannot run in parallel because it changes process-wide state.
	t.Setenv("LISTEN_ADDR", "127.0.0.1:8181")
	t.Setenv("READ_TIMEOUT", "4s")
	t.Setenv("WRITE_TIMEOUT", "20s")
	t.Setenv("SHUTDOWN_GRACE_PERIOD", "5s")
	t.Setenv("LOG_LEVEL", "info")

	got, err := config.Load()
	if err != nil {
		t.Fatalf("Load returned unexpected error: %v", err)
	}
	if got.ListenAddr != "127.0.0.1:8181" || got.ReadTimeout != 4*time.Second {
		t.Errorf("Load did not use the process environment: %+v", got)
	}

	t.Setenv("LOG_LEVEL", "invalid")
	if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), "load gateway configuration") {
		t.Errorf("Load error = %v, want a wrapped configuration error", err)
	}
}
