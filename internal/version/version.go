// Package version holds the build version reported by the gateway.
package version

// Version is the running release. Release builds override it with
// -ldflags "-X github.com/mohittambi/go-llm-gateway/internal/version.Version=v0.0.1".
// It must remain a variable, not a constant, because the linker can only
// rewrite variables. A plain "go build" identifies itself as a development build.
var Version = "dev"
