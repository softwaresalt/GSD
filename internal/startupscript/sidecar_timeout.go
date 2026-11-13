package startupscript

import "time"

func startupSidecarTestTimeout() time.Duration {
	return 120 * time.Second
}
