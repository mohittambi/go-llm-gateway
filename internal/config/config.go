// Package config loads and validates the gateway's startup configuration.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultListenAddr          = ":8080"
	defaultReadTimeout         = 10 * time.Second
	defaultWriteTimeout        = 60 * time.Second
	defaultShutdownGracePeriod = 15 * time.Second
	defaultLogLevel            = "info"

	// These upper bounds catch unit mistakes, such as writing minutes where
	// seconds were intended, before an idle connection can live indefinitely.
	maxReadTimeout         = 5 * time.Minute
	maxWriteTimeout        = 30 * time.Minute
	maxShutdownGracePeriod = 10 * time.Minute

	maxTCPPort = 65535
)

// LookupEnv returns the value of an environment variable and whether it is set.
// It has the same signature as os.LookupEnv, which lets tests supply values
// without changing the process environment.
type LookupEnv func(name string) (string, bool)

// Config contains all settings read at startup. Treat it as immutable after Load.
type Config struct {
	// ListenAddr is the host and port on which the HTTP server listens.
	ListenAddr string
	// ReadTimeout limits how long a client may take to send a complete request.
	ReadTimeout time.Duration
	// WriteTimeout limits how long the server may take to write a response.
	WriteTimeout time.Duration
	// ShutdownGracePeriod is the total time allowed for draining requests after a signal.
	ShutdownGracePeriod time.Duration
	// LogLevel is the minimum severity written to the structured log.
	LogLevel slog.Level
}

// Load reads the configuration from the process environment.
// Unset variables take their defaults. It returns an error joining every
// invalid setting so an operator can fix them all in one restart.
func Load() (Config, error) {
	configuration, err := LoadFrom(os.LookupEnv)
	if err != nil {
		return Config{}, fmt.Errorf("load gateway configuration: %w", err)
	}
	return configuration, nil
}

// LoadFrom builds a configuration from the given lookup function.
// A variable that is set to an empty value is an error: an empty deployment
// secret or template value should not silently fall back to a default.
func LoadFrom(lookup LookupEnv) (Config, error) {
	listenAddr := readString(lookup, "LISTEN_ADDR", defaultListenAddr)
	readTimeout, readErr := readDuration(lookup, durationSetting{
		name:         "READ_TIMEOUT",
		defaultValue: defaultReadTimeout,
		maximum:      maxReadTimeout,
	})
	writeTimeout, writeErr := readDuration(lookup, durationSetting{
		name:         "WRITE_TIMEOUT",
		defaultValue: defaultWriteTimeout,
		maximum:      maxWriteTimeout,
	})
	shutdownGracePeriod, shutdownErr := readDuration(lookup, durationSetting{
		name:         "SHUTDOWN_GRACE_PERIOD",
		defaultValue: defaultShutdownGracePeriod,
		maximum:      maxShutdownGracePeriod,
	})
	logLevel, logErr := parseLogLevel(readString(lookup, "LOG_LEVEL", defaultLogLevel))

	configuration := Config{
		ListenAddr:          listenAddr,
		ReadTimeout:         readTimeout,
		WriteTimeout:        writeTimeout,
		ShutdownGracePeriod: shutdownGracePeriod,
		LogLevel:            logLevel,
	}

	validationErr := errors.Join(validateListenAddr(listenAddr), readErr, writeErr, shutdownErr, logErr)
	if validationErr != nil {
		return Config{}, validationErr
	}
	return configuration, nil
}

// readString returns the default only when the variable is absent.
func readString(lookup LookupEnv, name string, defaultValue string) string {
	value, isSet := lookup(name)
	if !isSet {
		return defaultValue
	}
	return value
}

// durationSetting describes one duration variable and its allowed range.
type durationSetting struct {
	name         string
	defaultValue time.Duration
	maximum      time.Duration
}

// readDuration parses a positive duration such as "10s" or "1m".
func readDuration(lookup LookupEnv, setting durationSetting) (time.Duration, error) {
	rawValue, isSet := lookup(setting.name)
	if !isSet {
		return setting.defaultValue, nil
	}

	duration, err := time.ParseDuration(rawValue)
	if err != nil {
		// Do not echo the raw value: an operator might have put a secret in the
		// wrong variable, and startup errors end up in collected logs.
		return 0, fmt.Errorf("%s must be a duration with a unit, such as 10s or 1m", setting.name)
	}

	// In net/http, zero means no timeout. Rejecting it prevents an accidental
	// setting from removing the server's protection against slow clients.
	if duration <= 0 || duration > setting.maximum {
		return 0, fmt.Errorf("%s must be greater than 0 and at most %s, got %s", setting.name, setting.maximum, duration)
	}
	return duration, nil
}

// validateListenAddr accepts host:port, including ":8080" for all interfaces
// and "[::1]:8080" for IPv6. Port 0 asks the operating system for a free port,
// which is useful when tests start several servers at once.
func validateListenAddr(listenAddr string) error {
	_, portText, err := net.SplitHostPort(listenAddr)
	if err != nil {
		return errors.New(`LISTEN_ADDR must be in host:port form, for example ":8080" or "127.0.0.1:8080"`)
	}

	// ParseInt would accept a leading "+" or "-", so require decimal digits first.
	if portText == "" || strings.Trim(portText, "0123456789") != "" {
		return errors.New("LISTEN_ADDR port must be a number between 0 and 65535")
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port > maxTCPPort {
		return errors.New("LISTEN_ADDR port must be a number between 0 and 65535")
	}
	return nil
}

// parseLogLevel accepts the four standard slog levels, ignoring letter case.
func parseLogLevel(rawValue string) (slog.Level, error) {
	switch strings.ToLower(rawValue) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return slog.LevelInfo, errors.New("LOG_LEVEL must be one of debug, info, warn, or error")
	}
}
