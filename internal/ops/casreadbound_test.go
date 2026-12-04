package ops

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestReviewFixCASRejectsOversizedReadBeforeMutation(t *testing.T) {
	root := t.TempDir()
	rel := "target.json"
	if err := os.WriteFile(filepath.Join(root, rel), []byte(stringsOf('x', 17)), 0o600); err != nil {
		t.Fatal(err)
	}
	mutated := false
	_, err := CASWriteWithBackoff(context.Background(), root, rel, CASBackoffConfig{MaxReadBytes: 16}, func(FilePreState) ([]byte, error) {
		mutated = true
		return []byte("replacement"), nil
	})
	if err == nil || mutated {
		t.Fatalf("oversized target reached mutation: mutated=%v err=%v", mutated, err)
	}
}

func stringsOf(value byte, count int) []byte {
	data := make([]byte, count)
	for index := range data {
		data[index] = value
	}
	return data
}
