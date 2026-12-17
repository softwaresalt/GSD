package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/review"
	"github.com/softwaresalt/GSD/internal/session"
)

func TestShipRealBacklogitLifecycle(t *testing.T) {
	t.Run("coarse close", func(t *testing.T) { testShipRealBacklogitLifecycle(t, false) })
	t.Run("close bundle", func(t *testing.T) { testShipRealBacklogitLifecycle(t, true) })
}

func testShipRealBacklogitLifecycle(t *testing.T, closeBundle bool) {
	binary := installTestBacklogit(t)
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
		"--dependencies", delib, "--section", "description=Implement the lifecycle.\n\n## File Budget\n\n- value.go")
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
	requireText(gsd(1, "ship", "close", shipment, "--dry-run", "--session-id", owner, "--timeout", "3601"), "timeout")
	requireText(gsd(0, "ship", "close", shipment, "--dry-run", "--session-id", owner, "--timeout", "60"), `"mutation_possible": "no"`)
	delta, err := gates.ComputeLeafDelta(ws, before)
	if err != nil || len(delta.ChangedPaths) != 0 {
		t.Fatalf("dry-run changed the workspace: %+v, %v", delta, err)
	}
	requireText(gsd(1, "ship", "close", shipment, "--session-id", owner), "CASCADE_APPROVAL_REQUIRED")
	legacyArgs := []string{"shipment", "close-bundle", "--shipment", shipment, "--session-id", owner, "--in-branch", "--anchor-sha", head}
	if closeBundle {
		requireText(gsd(2, legacyArgs...), "cannot safely execute SAFE_CLOSE")
		unchanged, err := gates.ComputeLeafDelta(ws, before)
		if err != nil || len(unchanged.ChangedPaths) != 0 {
			t.Fatalf("unsupported SAFE_CLOSE changed the workspace: %+v, %v", unchanged, err)
		}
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
}

func installTestBacklogit(t *testing.T) string {
	t.Helper()
	name := "backlogit"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	source := os.Getenv("GSD_TEST_BACKLOGIT")
	if source == "" {
		source = filepath.Join("..", "..", ".bin", name)
		if _, err := os.Stat(source); os.IsNotExist(err) {
			var lookupErr error
			source, lookupErr = exec.LookPath(name)
			if lookupErr != nil {
				t.Skip("no local Backlogit binary in the checkout or on PATH")
			}
		} else if err != nil {
			t.Fatal(err)
		}
	}
	in, err := os.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = in.Close() }()
	dir := filepath.Join(t.TempDir(), ".bin")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.Copy(out, in)
	if closeErr := out.Close(); err != nil || closeErr != nil {
		t.Fatalf("copy test Backlogit: %v, close: %v", err, closeErr)
	}
	return path
}
