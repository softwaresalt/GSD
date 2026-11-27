package cli

import (
	"strings"
	"testing"
)

func TestReviewCLIValidation(t *testing.T) {
	for _, argv := range [][]string{
		{"harvest-pr", "0", "--repo", "owner/repo"},
		{"harvest-pr", "1", "--repo", "-bad/repo"},
		{"escape-prompt", "--max-tokens", "151"},
	} {
		var stdout, stderr strings.Builder
		if rc := runReview(argv, &stdout, &stderr); rc == 0 {
			t.Fatalf("argv accepted: %v", argv)
		}
	}
}
