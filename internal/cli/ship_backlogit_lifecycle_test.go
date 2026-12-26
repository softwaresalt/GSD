package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogexec"
	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/review"
	"github.com/softwaresalt/GSD/internal/session"
)

func TestShipRealBacklogitLifecycle(t *testing.T) {
	t.Run("coarse close", func(t *testing.T) { testShipRealBacklogitLifecycle(t, false) })
	t.Run("close bundle", func(t *testing.T) { testShipRealBacklogitLifecycle(t, true) })
}

// installPublishedTestBacklogit copies the published v1.13.0 fixture into an isolated workspace and returns its
// path. It skips only when no fixture is selected, the checkout has no .bin Backlogit and the published
// fixture is not required; a required, missing or mismatching fixture always fails.
func installPublishedTestBacklogit(t *testing.T) string {
	t.Helper()
	required := os.Getenv("GSD_REQUIRE_PUBLISHED_BACKLOGIT") == "true"
	explicit := strings.TrimSpace(os.Getenv("GSD_TEST_BACKLOGIT"))
	if required && explicit == "" {
		t.Fatal("published Backlogit required: GSD_TEST_BACKLOGIT is unset")
	}
	if baseline, _ := publishedTestBacklogitDigests(); explicit == "" && baseline == "" {
		t.Skipf("published Backlogit fixture is unavailable on %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	checkout, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := selectTestBacklogit(explicit, checkout)
	if !required && errors.Is(err, errTestBacklogitMissing) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	return writeTestBacklogit(t, t.TempDir(), raw)
}

func testShipRealBacklogitLifecycle(t *testing.T, closeBundle bool) {
	binary := installPublishedTestBacklogit(t)
	version, commit, _, err := gates.ProbeBacklogitVersionCLI(binary, 10*time.Second)
	if err != nil {
		t.Fatalf("probe published fixture: %v", err)
	}
	if err := backlogexec.VerifyCloseBaseline(version, commit); err != nil {
		t.Fatalf("published fixture %s (%s) is not the certified close build for %s/%s: %v", version, commit, runtime.GOOS, runtime.GOARCH, err)
	}
	ws := filepath.Dir(filepath.Dir(binary))
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	t.Setenv(backlogroot.OverrideEnv, ".backlog")
	t.Setenv("GSD_SESSION_ID", "")
	home, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GSD_HOME", home)
	run := func(exe string, args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), exe, args...)
		cmd.Dir = ws
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v: %v\n%s", filepath.Base(exe), args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git := func(args ...string) string { return run(gitPath, args...) }
	backlog := func(args ...string) string {
		t.Helper()
		return run(binary, append([]string{"--cwd", ws, "--no-update-check", "--log-level", "error"}, args...)...)
	}
	backlogID := func(args ...string) string {
		t.Helper()
		args = append([]string{"--jsonrpc"}, args...)
		out := backlog(args...)
		var envelope struct {
			Result json.RawMessage `json:"result"`
		}
		if err := json.Unmarshal([]byte(out), &envelope); err != nil {
			t.Fatalf("Backlogit %v did not return an ID: %v\n%s", args, err, out)
		}
		var msg string
		if err := json.Unmarshal(envelope.Result, &msg); err == nil {
			if id := regexp.MustCompile(`\b\d+(?:\.\d+)*-[A-Z]+\b`).FindString(msg); id != "" {
				return id
			}
		}
		var item struct{ ID string }
		if err := json.Unmarshal(envelope.Result, &item); err != nil || item.ID == "" {
			t.Fatalf("Backlogit %v did not return an artifact ID: %s", args, out)
		}
		return item.ID
	}
	artifactResultID := func(args ...string) string {
		t.Helper()
		out := backlog(args...)
		var result struct {
			Artifact struct {
				ID string `json:"id"`
			} `json:"artifact"`
		}
		if err := json.Unmarshal([]byte(out), &result); err != nil || result.Artifact.ID == "" {
			t.Fatalf("Backlogit %v did not return an artifact: %v\n%s", args, err, out)
		}
		return result.Artifact.ID
	}
	gsd := func(want int, args ...string) string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		rc := Run(append(args, "--workspace", ws, "--json"), &stdout, &stderr)
		if rc != want {
			t.Fatalf("gsd %v exited %d, want %d\n%s\n%s", args, rc, want, &stdout, &stderr)
		}
		return stdout.String()
	}
	requireText := func(output, want string) {
		t.Helper()
		if !strings.Contains(output, want) {
			t.Fatalf("missing %q in %s", want, output)
		}
	}
	write := func(name, body string) { holdWriteFile(t, ws, name, body) }

	git("init", "-q", "-b", "main")
	git("config", "user.name", "Lifecycle Test")
	git("config", "user.email", "lifecycle@example.invalid")
	git("config", "core.autocrlf", "false")
	backlog("init")
	// Published Backlogit builds also install a bootstrap binary into their storage root.
	write(".gitignore", ".bin/\n.gsd/runtime/\n.gsd/gates/\n/.backlog/backlogit\n/.backlog/backlogit.exe\n.backlog/*.db*\n.backlog/.locks/\n.backlog/logs/\n.backlog/runtime/\n.backlog/hooks_queue.jsonl\n")
	write(".gsd/config.yaml", "schema_version: '1.5.0'\nworkflow:\n  pr_mode: combined\n  enforce_session_per_shipment: true\nbacklog:\n  tool: backlogit\n  directory: .backlog\n")
	write(".gsd/harness-manifest.yaml", "{}\n")
	write("go.mod", "module example.invalid/lifecycle\n\ngo 1.24\n")
	write("value.go", "package lifecycle\n\nconst Value = 0\n")
	write("value_test.go", "package lifecycle\n\nimport \"testing\"\n\nfunc TestValue(t *testing.T) {\n\tif Value != 1 {\n\t\tt.Fatal(\"lifecycle implementation did not land\")\n\t}\n}\n")

	var stash struct {
		ID string `json:"id"`
	}
	if out := backlog("stash", "add", "Plan the native lifecycle", "--kind", "feature"); json.Unmarshal([]byte(out), &stash) != nil || stash.ID == "" {
		t.Fatalf("could not create source stash: %s", out)
	}
	sourceDelib := artifactResultID("deliberate", stash.ID, "--title", "Lifecycle design", "--problem-frame", "Choose the lifecycle design")
	feature := artifactResultID("stash", "harvest", stash.ID, "--type", "feature", "--title", "Lifecycle")
	delib := backlogID("add", "--type", "deliberation", "--title", "Adopt lifecycle", "--section", "problem-frame=Settle the lifecycle decision")
	task := backlogID("add", "--type", "task", "--parent", feature, "--title", "Implement lifecycle",
		"--dependencies", delib, "--section", "description=Implement the lifecycle.\n\n## File Budget\n\n- `value.go`")
	shipment := backlogID("shipment", "create", "--title", "Lifecycle", "--items", feature+","+task)
	git("add", ".")
	git("commit", "-qm", "stage native backlog")
	base := git("rev-parse", "HEAD")
	origin := filepath.Join(ws, ".git", "origin.git")
	git("init", "-q", "--bare", "-b", "main", origin)
	git("remote", "add", "origin", origin)
	git("push", "-q", "origin", "main")
	git("switch", "-c", "feat/lifecycle")

	const owner = "lifecycle-owner"
	ownerPID := strconv.Itoa(os.Getpid())
	requireText(gsd(0, "ship", "start", shipment, "--session-id", owner, "--owner-pid", ownerPID), `"status": "PASS"`)
	lease, err := session.Status(t.Context(), ws, shipment)
	if err != nil || lease.SessionID != owner || lease.Phase != session.PhaseExecuting {
		t.Fatalf("ship lease = %+v, %v", lease, err)
	}
	requireText(gsd(0, "ship", "start", shipment, "--session-id", owner, "--owner-pid", ownerPID), "shipment already active")
	requireText(gsd(1, "ship", "start", shipment, "--session-id", "stale-owner", "--owner-pid", ownerPID), "SESSION_ALREADY_ACTIVE")
	root := filepath.Join(ws, ".backlog")
	if loc, _, fm := gates.LocateItemFile(root, task); loc != "queue" || fm["status"] != "active" {
		t.Fatalf("claim did not activate member %s: location=%s, status=%v", task, loc, fm["status"])
	}

	const snapshot = ".gsd/runtime/lifecycle-leaf.json"
	write("value.go", "package lifecycle\n\nconst Value = 1\n")
	run("go", "test", "./...")
	backlog("move", task, "--status", "done")
	backlog("move", feature, "--status", "done")
	git("add", ".backlog")
	git("commit", "-qm", "record completed backlog transitions")
	// In-branch close binds its review receipt to the last, source-only commit.
	gsd(0, "gate", "leaf-diff", "--capture", snapshot)
	git("add", "value.go")
	git("commit", "-qm", "implement lifecycle")
	head := git("rev-parse", "HEAD")
	gsd(0, "workflow", "task-finish", "--shipment", shipment, "--task", task, "--head", head,
		"--baseline", snapshot, "--owned", "value.go", "--base", "main", "--since", "main",
		"--runner", "go test ./...", "--session-id", owner)
	gsd(0, "workflow", "rubber-duck-receipt", "--shipment", shipment, "--task", task,
		"--head", head, "--verdict", "PASS", "--p0", "0", "--p1", "0", "--session-id", owner)
	if _, err := review.WriteReviewCycleReceipt(t.Context(), ws, shipment, review.ReviewCycleReceipt{
		SchemaVersion: review.ReviewCycleReceiptSchemaVersion, ShipmentID: shipment, SubjectID: feature,
		BaseOID: base, Cycle1HeadOID: head, DistinctModelRoutes: review.MinAdversarialDistinctModels,
	}); err != nil {
		t.Fatal(err)
	}

	requireText(gsd(0, "ship", "verify", "--shipment", shipment, "--session-id", owner), `"status": "PASS"`)
	before, err := gates.CaptureLeafDispatchSnapshot(ws)
	if err != nil {
		t.Fatal(err)
	}
	records := backlogRootRecords(t, root)
	requireText(gsd(1, "ship", "close", shipment, "--dry-run", "--session-id", owner, "--timeout", "3601"), "timeout")
	requireText(gsd(0, "ship", "close", shipment, "--dry-run", "--session-id", owner, "--timeout", "60"), `"mutation_possible": "no"`)
	delta, err := gates.ComputeLeafDelta(ws, before)
	if err != nil || len(delta.ChangedPaths) != 0 {
		t.Fatalf("dry-run changed the workspace: %+v, %v", delta, err)
	}
	requireBacklogRecordsUnchanged(t, root, records, "dry-run close")
	requireText(gsd(1, "ship", "close", shipment, "--session-id", owner), "CASCADE_APPROVAL_REQUIRED")
	requireBacklogRecordsUnchanged(t, root, records, "close without approval")
	legacyArgs := []string{"shipment", "close-bundle", "--shipment", shipment, "--session-id", owner, "--in-branch", "--anchor-sha", head}
	if closeBundle {
		requireText(gsd(2, legacyArgs...), "CASCADE_APPROVAL_REQUIRED")
		unchanged, err := gates.ComputeLeafDelta(ws, before)
		if err != nil || len(unchanged.ChangedPaths) != 0 {
			t.Fatalf("denied close-bundle changed the workspace: %+v, %v", unchanged, err)
		}
		requireBacklogRecordsUnchanged(t, root, records, "close-bundle without approval")
		requireText(gsd(0, append(legacyArgs, "--allow-cascade", "--operator-reason", "isolated lifecycle fixture")...), `"postcondition_verdict": "pass"`)
	} else {
		requireText(gsd(0, "ship", "close", shipment, "--session-id", owner,
			"--allow-cascade", "--operator-reason", "isolated lifecycle fixture"), `"status": "PASS"`)
	}
	closedLease, err := session.Status(t.Context(), ws, shipment)
	if err != nil || closedLease.Phase != session.PhaseInBranchClosed || closedLease.AnchorSHA != head {
		t.Fatalf("closed lease = %+v, %v", closedLease, err)
	}
	archived := map[string]string{shipment: "shipped", feature: "done", task: "done"}
	for id, status := range archived {
		if loc, _, fm := gates.LocateItemFile(root, id); loc != "archive" || fm["archived_status"] != status {
			t.Fatalf("%s: location=%s archived_status=%v, want archive/%s", id, loc, fm["archived_status"], status)
		}
		requireText(backlog("get", id, "--format", "json"), `"archived_status": "`+status+`"`)
	}
	if loc, _, fm := gates.LocateItemFile(root, delib); loc != "queue" || fm["status"] != "queued" {
		t.Fatalf("dependency-only deliberation was modified by close: location=%s, status=%v", loc, fm["status"])
	}
	provenance := ".backlog/queue/" + sourceDelib + ".md"
	if loc, _, fm := gates.LocateItemFile(root, sourceDelib); loc != "archive" || fm["archived_status"] != "done" ||
		fm["archived_from"] != provenance {
		t.Fatalf("explicitly linked deliberation not archived by Backlogit: location=%s, metadata=%v", loc, fm)
	}
	repair, err := gates.ApplyLinkedDeliberationDispositions(ws, shipment, "accepted", false, "")
	if err != nil || repair.AppliedCount != 1 {
		t.Fatalf("native archived deliberation repair: %+v, %v", repair, err)
	}
	requireText(backlog("get", sourceDelib, "--format", "json"), `"archived_status": "accepted"`)
	index := backlog("query", "SELECT id FROM items WHERE status = 'archived'")
	for id := range archived {
		requireText(index, id)
	}
	requireText(backlog("doctor"), "No issues")
	requireText(backlog("status"), "archived")

	// GSD's locks, journal and evidence live outside the backlog root; only Backlogit's own layout is inside.
	assertBacklogRootLayout(t, root)
	evidencePath := filepath.Join(ws, "docs", "closure", "evidence", shipment+"-"+feature+"-close-evidence.json")
	rawEvidence, err := os.ReadFile(evidencePath)
	if err != nil {
		t.Fatalf("close evidence must be retained outside the backlog root: %v", err)
	}
	var evidence struct {
		EngineVerdict string `json:"engine_verdict"`
		MutationState string `json:"mutation_state"`
		PostClose     struct {
			Audit struct {
				Entries []struct {
					ID string `json:"deliberation_id"`
				} `json:"entries"`
			} `json:"linked_deliberation_audit"`
		} `json:"post_close"`
	}
	if err := json.Unmarshal(rawEvidence, &evidence); err != nil || evidence.EngineVerdict != "VERIFIED" || evidence.MutationState != "completed" {
		t.Fatalf("close evidence %s: %+v, %v", evidencePath, evidence, err)
	}
	audited := false
	for _, entry := range evidence.PostClose.Audit.Entries {
		audited = audited || entry.ID == sourceDelib
	}
	if !audited {
		t.Fatalf("linked deliberation %s missing from the retained close evidence: %s", sourceDelib, rawEvidence)
	}
	if _, err := os.Stat(filepath.Join(ws, ".gsd", "gates", "cascade-close", shipment+"-"+feature+".journal", "outcome.json")); err != nil {
		t.Fatalf("close journal must be retained outside the backlog root: %v", err)
	}
}

// backlogRootRecords digests the files under a Backlogit root that a close that does nothing must leave alone;
// the engine's cache, locks, logs, hook queue and bootstrap executable are runtime state and are skipped.
func backlogRootRecords(t *testing.T, root string) map[string]string {
	t.Helper()
	records := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		base := filepath.Base(rel)
		if strings.HasPrefix(rel, ".locks/") || strings.HasPrefix(rel, "logs/") || strings.HasSuffix(base, ".lock") ||
			strings.HasPrefix(rel, "backlogit.db") || rel == "hooks_queue.jsonl" || rel == "backlogit" || rel == "backlogit.exe" {
			return nil
		}
		raw, err := os.ReadFile(path)
		records[rel] = fmt.Sprintf("%x", sha256.Sum256(raw))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return records
}

func requireBacklogRecordsUnchanged(t *testing.T, root string, before map[string]string, what string) {
	t.Helper()
	if after := backlogRootRecords(t, root); !maps.Equal(before, after) {
		t.Fatalf("%s changed the backlog records:\nbefore %v\nafter  %v", what, before, after)
	}
}

// assertBacklogRootLayout fails on any file under the backlog root that is not part of Backlogit's own layout.
func assertBacklogRootLayout(t *testing.T, root string) {
	t.Helper()
	recordName := regexp.MustCompile(`^\d+(\.\d+)*-[A-Z]+\.md$`)
	topLevel := map[string]bool{
		"backlogit.db": true, "backlogit.db-wal": true, "backlogit.db-shm": true, "backlogit.exe": true, "backlogit": true,
		"config.yaml": true, "header-def.yaml": true, "hooks.yaml": true, "hooks_queue.jsonl": true,
		"migration.yaml": true, "registry.yaml": true, "stash.jsonl": true,
	}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		dir, base := filepath.ToSlash(filepath.Dir(rel)), filepath.Base(rel)
		switch {
		case dir == "." && topLevel[base],
			strings.HasPrefix(rel, ".locks/"),
			dir == "logs" && strings.HasSuffix(base, ".jsonl"),
			dir == "templates" && strings.HasSuffix(base, ".md"),
			dir == "archive" && base == "stash.jsonl",
			(dir == "queue" || dir == "archive") && (recordName.MatchString(base) || (strings.HasPrefix(base, ".") && strings.HasSuffix(base, ".lock"))):
			return nil
		}
		t.Errorf("unexpected file in the backlog root, GSD must write only outside it: %s", rel)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
