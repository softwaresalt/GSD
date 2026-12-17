package cli

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/deploy"
	"github.com/softwaresalt/GSD/internal/version"
)

const defaultVersionCheckTimeout = 3 * time.Second

var resolveVersionReleaseTagFunc = deploy.ResolveReleaseTag

// VersionUsage is the `gsd version` usage text.
const VersionUsage = `gsd version — print the installed version and check for newer releases

Usage:
  gsd version [--no-update-check] [--release-url <url>]

Environment:
  GSD_NO_UPDATE_CHECK   Set to 1, true, or yes to skip the release check
  GSD_RELEASE_URL       Override the release lookup base URL (https, or http on loopback)
`

func isVersionUpdateCheckDisabledEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("GSD_NO_UPDATE_CHECK"))) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

func isLoopbackHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func validateVersionReleaseURL(raw string) (string, error) {
	val := strings.TrimSpace(raw)
	if val == "" || strings.HasPrefix(val, "-") {
		return "", fmt.Errorf("invalid value %q", raw)
	}
	u, err := url.Parse(val)
	if err != nil || !u.IsAbs() || u.Host == "" {
		return "", fmt.Errorf("must be an absolute URL with host: %q", val)
	}
	if u.User != nil {
		return "", fmt.Errorf("userinfo not permitted in release URL")
	}
	if u.ForceQuery || u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(val, "?#") {
		return "", fmt.Errorf("query and fragment not permitted in release URL")
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return val, nil
	case "http":
		if !isLoopbackHost(u.Host) {
			return "", fmt.Errorf("cleartext http release URL allowed only for loopback hosts")
		}
		return val, nil
	default:
		return "", fmt.Errorf("unsupported release URL scheme %q (expected https)", u.Scheme)
	}
}

func runVersion(args []string, stdout, stderr io.Writer) int {
	noUpdateCheck := false
	releaseURL := ""
	releaseURLSet := false

	assignReleaseURL := func(raw string) bool {
		if releaseURLSet {
			writeln(stderr, "Duplicate --release-url flag")
			return false
		}
		validated, err := validateVersionReleaseURL(raw)
		if err != nil {
			writef(stderr, "Invalid value for --release-url: %v\n", err)
			return false
		}
		releaseURL = validated
		releaseURLSet = true
		return true
	}

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--help" || arg == "-h" || arg == "help":
			write(stdout, VersionUsage)
			return 0
		case arg == "--no-update-check":
			noUpdateCheck = true
		case arg == "--release-url":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --release-url")
				return 2
			}
			if !assignReleaseURL(args[i]) {
				return 2
			}
		case strings.HasPrefix(arg, "--release-url="):
			if !assignReleaseURL(strings.TrimPrefix(arg, "--release-url=")) {
				return 2
			}
		case strings.HasPrefix(arg, "-"):
			writef(stderr, "Unknown flag for version: %s\n", arg)
			return 2
		default:
			writef(stderr, "Unexpected argument for version: %s\n", arg)
			return 2
		}
	}

	if !noUpdateCheck && isVersionUpdateCheckDisabledEnv() {
		noUpdateCheck = true
	}
	if !noUpdateCheck && !releaseURLSet {
		if envURL := strings.TrimSpace(os.Getenv("GSD_RELEASE_URL")); envURL != "" {
			validated, err := validateVersionReleaseURL(envURL)
			if err != nil {
				// Fail open for untrusted/malformed env overrides without blocking `gsd version`.
				noUpdateCheck = true
			} else {
				releaseURL = validated
			}
		}
	}

	writeln(stdout, version.Version)

	if !noUpdateCheck {
		ctx, cancel := context.WithTimeout(context.Background(), defaultVersionCheckTimeout)
		defer cancel()
		if tag, _, err := resolveVersionReleaseTagFunc(ctx, releaseURL); err == nil {
			if statusLine := version.FormatUpdateStatus(version.Version, tag); statusLine != "" {
				writeln(stdout, statusLine)
			}
		}
	}
	return 0
}
