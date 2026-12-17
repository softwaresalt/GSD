package workflow

import (
	"context"
	"path/filepath"
	"testing"
)

func TestCodeTreeOIDAndPrePRReceiptReuse(t *testing.T) {
	root := t.TempDir()
	mustWorkflowGit(t, root, "init", "-q")
	mustWorkflowGit(t, root, "config", "user.name", "test")
	mustWorkflowGit(t, root, "config", "user.email", "test@example.invalid")
	writeWorkflowHarnessFile(t, root, "internal/source.go", "package source\n")
	writeWorkflowHarnessFile(t, root, ".backlogit/stash.jsonl", "{}\n")
	mustWorkflowGit(t, root, "add", ".")
	mustWorkflowGit(t, root, "commit", "-qm", "source")
	head := mustWorkflowGit(t, root, "rev-parse", "HEAD")
	ctx := context.Background()
	oid, err := CodeTreeOID(ctx, root, head)
	if err != nil || len(oid) != 64 {
		t.Fatalf("initial code tree OID = %q, %v", oid, err)
	}

	receipt := workflowPrePRReceipt{
		Passed: true, SchemaVersion: "1.0.0", ShipmentID: "17-S",
		HeadSHA: head, CodeTreeOID: oid, CodeTreeDigest: "legacy",
		CanonicalRunner: "go test ./...", LinuxCIMode: "disabled",
		LinuxCIStatus: "SKIPPED_NOT_REQUESTED", OSArchToolFingerprint: "go",
	}
	for _, path := range []string{
		"docs/closure/17-S.md", "docs/memory/run.md", "docs/reviews/17-S.md", ".backlogit/stash.jsonl", ".backlog/archive.md",
		"internal/source.go", "templates/agent.md.tmpl", ".github/workflows/build.yml",
		"docs/reviews/probe_test.go", "docs/closure/evidence/17-S.json", "docs/closure/attestation.md",
	} {
		t.Run(path, func(t *testing.T) {
			// Each candidate is a child of the same original verification commit.
			mustWorkflowGit(t, root, "switch", "-q", "--detach", head)
			content := "changed\n"
			if path == "docs/closure/attestation.md" {
				content = "---\nclosure_status: READY\n---\n# Attestation\n"
			}
			writeWorkflowHarnessFile(t, root, path, content)
			mustWorkflowGit(t, root, "add", filepath.ToSlash(path))
			mustWorkflowGit(t, root, "commit", "-qm", "candidate")
			candidate := mustWorkflowGit(t, root, "rev-parse", "HEAD")
			got, err := CodeTreeOID(ctx, root, candidate)
			if err != nil {
				t.Fatal(err)
			}
			want := path == "docs/closure/17-S.md" || path == "docs/memory/run.md" ||
				path == "docs/reviews/17-S.md" || path == ".backlogit/stash.jsonl" || path == ".backlog/archive.md"
			if (got == oid) != want {
				t.Fatalf("candidate OID = %q, original %q, want equal: %t", got, oid, want)
			}
			reused, err := workflowPrePRReceiptReusable(ctx, root, receipt, workflowPrePRReuseIdentity{
				ShipmentID: receipt.ShipmentID, CandidateHeadSHA: candidate,
				CodeTreeOID: got, CodeTreeDigest: "changed legacy digest",
				CanonicalRunner: receipt.CanonicalRunner, LinuxCIMode: receipt.LinuxCIMode,
				LinuxCIStatus: receipt.LinuxCIStatus, OSArchToolFingerprint: receipt.OSArchToolFingerprint,
			})
			if err != nil || reused != want {
				t.Fatalf("pre-PR receipt reusable = %t, %v, want %t", reused, err, want)
			}
		})
	}
}

func TestCodeTreeOIDRespectsConfiguredEvidenceRoots(t *testing.T) {
	root := t.TempDir()
	mustWorkflowGit(t, root, "init", "-q")
	mustWorkflowGit(t, root, "config", "user.name", "test")
	mustWorkflowGit(t, root, "config", "user.email", "test@example.invalid")
	writeWorkflowHarnessFile(t, root, ".gsd/config.yaml", "docs:\n  root: knowledge\n  subdirectories:\n    closure: outcomes\nbacklog:\n  directory: work-items\n")
	mustWorkflowGit(t, root, "add", ".")
	mustWorkflowGit(t, root, "commit", "-qm", "config")
	ctx := context.Background()
	initial, err := CodeTreeOID(ctx, root, mustWorkflowGit(t, root, "rev-parse", "HEAD"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"knowledge/memory/run.md", "knowledge/outcomes/note.md", "work-items/stash.jsonl"} {
		writeWorkflowHarnessFile(t, root, path, "# Evidence\n")
	}
	mustWorkflowGit(t, root, "add", ".")
	mustWorkflowGit(t, root, "commit", "-qm", "evidence only")
	next, err := CodeTreeOID(ctx, root, mustWorkflowGit(t, root, "rev-parse", "HEAD"))
	if err != nil || next != initial {
		t.Fatalf("configured evidence changed the code tree: %q -> %q (%v)", initial, next, err)
	}
}
