package safefs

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

func TestReviewFixCASRejectsOversizedNormalizedCandidate(t *testing.T) {
	root := t.TempDir()
	rel := "new.json"
	_, err := CASWriteWithBackoff(context.Background(), root, rel, CASBackoffConfig{MaxReadBytes: 16}, func(FilePreState) ([]byte, error) {
		return stringsOf('x', 17), nil
	})
	if err == nil {
		t.Fatal("oversized normalized candidate was published")
	}
	if _, statErr := os.Stat(filepath.Join(root, rel)); !os.IsNotExist(statErr) {
		t.Fatalf("oversized normalized candidate left a file: %v", statErr)
	}
}

func stringsOf(value byte, count int) []byte {
	data := make([]byte, count)
	for index := range data {
		data[index] = value
	}
	return data
}
