package cli

import "time"

func kbdbSessionReadTimeout() time.Duration {
	return 90 * time.Second
}

func kbdbSessionEOFTimeout() time.Duration {
	return 10 * time.Second
}

func kbdbConformanceSuiteTimeout() time.Duration {
	return 300 * time.Second
}
