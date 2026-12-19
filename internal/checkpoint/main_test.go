package checkpoint

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	scanStabilizationPause = 0
	os.Exit(m.Run())
}
