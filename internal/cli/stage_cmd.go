package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/preprci"
	"github.com/softwaresalt/GSD/internal/safefs"
	"github.com/softwaresalt/GSD/internal/verifyworkspace"
	"github.com/softwaresalt/GSD/internal/workflow"
)

const stageUsage = `Usage: gsd stage verify [--shipment ID] [--plan PATH] [--base REF]
                        [--workspace PATH] [--json|--format toon|json|text]
`

func runStage(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || hasHelpFlag(args) {
		write(stdout, stageUsage)
		return 0
	}
	if args[0] != "verify" {
		writef(stderr, "unknown stage command %q\n", args[0])
		return 2
	}
	flags, err := parseCommandFlags(args[1:], map[string]bool{
		"--workspace": true, "--shipment": true, "--plan": true, "--base": true,
	}, nil, FormatText)
	if err == nil {
		err = allowCommandFormats(flags, FormatText, FormatJSON, FormatTOON)
	}
	if err != nil {
		writeln(stderr, err)
		return 2
	}
	shipment := flags.values["--shipment"]
	if shipment != "" {
		if _, err := gates.ValidateClosureID(shipment, "shipment_id"); err != nil {
			writeln(stderr, err)
			return 2
		}
	}
	workspace, err := lifecycleWorkspace(flags)
	if err != nil {
		writeln(stderr, err)
		return 2
	}
	ctx := context.Background()
	report := lifecycleReport{Command: "stage verify", Shipment: shipment}
	base, err := workflow.ResolveCommit(ctx, workspace, lifecycleBase(flags))
	if err == nil {
		quality, runErr := preprci.RunGenericCIGates(ctx, workspace, base)
		if runErr == nil && !quality.Pass {
			runErr = errors.New(strings.Join(quality.Errors, "; "))
		}
		if runErr == nil {
			runErr = preprci.CheckPendingMarkdown(ctx, workspace)
		}
		report.check("frontmatter_and_markdown", nil, runErr)
	} else {
		report.check("frontmatter_and_markdown", nil, err)
	}
	stageRenderCheck(ctx, workspace, &report)
	stageDAGCheck(workspace, shipment, &report)
	if shipment != "" {
		report.check("file_budgets", nil, gates.CheckShipmentFileBudgets(workspace, shipment))
	} else {
		report.skip("file_budgets", "no shipment requested")
	}
	if plan := flags.values["--plan"]; plan != "" {
		report.check("plan_cadence", nil, stageCheckPlan(workspace, plan))
	} else {
		report.skip("plan_cadence", "no plan requested")
	}
	return report.emit(flags.format, stdout, stderr)
}

func lifecycleBase(flags commandFlags) string {
	if value := flags.values["--base"]; value != "" {
		return value
	}
	return "main"
}

func stageRenderCheck(ctx context.Context, workspace string, report *lifecycleReport) {
	raw, _, err := safefs.ReadContainedReviewFile(workspace, filepath.Join(".gsd", "harness-manifest.yaml"), 4<<20)
	var manifest struct {
		InstallMode string `yaml:"install_mode"`
	}
	if os.IsNotExist(err) {
		report.skip("render_self", "workspace does not have a harness manifest")
		return
	}
	if err == nil {
		err = yaml.Unmarshal(raw, &manifest)
	}
	if err != nil {
		report.check("render_self", nil, err)
		return
	}
	if manifest.InstallMode != "self-install" {
		report.skip("render_self", "workspace is not in self-install mode")
		return
	}
	rendered, err := verifyworkspace.RenderSelf(ctx, workspace, verifyworkspace.RenderSelfOptions{Check: true})
	if err == nil && len(rendered.Changes) != 0 {
		err = fmt.Errorf("%d generated paths drifted; run gsd render-self", len(rendered.Changes))
	}
	report.check("render_self", rendered, err)
}

func stageDAGCheck(workspace, shipment string, report *lifecycleReport) {
	storage, err := backlogroot.Resolve(workspace, nil)
	if err != nil {
		var unavailable *backlogroot.UnavailableError
		if shipment == "" && errors.As(err, &unavailable) && !unavailable.Ambiguous &&
			unavailable.Reason == "backlog directory is unavailable" && stageBacklogCandidatesAbsent(workspace) {
			report.skip("dag_readiness", "backlog queue not found")
		} else {
			report.check("dag_readiness", nil, err)
		}
		return
	}
	nodes, err := gates.LoadDAGFromDirectory(filepath.Join(storage, "queue"))
	if err != nil {
		report.check("dag_readiness", nil, err)
		return
	}
	archived := make(map[string]bool)
	{
		archive := filepath.Join(storage, "archive")
		if _, statErr := os.Stat(archive); statErr == nil {
			var archivedNodes map[string]gates.DAGNode
			archivedNodes, err = gates.LoadDAGFromDirectory(archive)
			for id := range archivedNodes {
				archived[id] = true
			}
		} else if !os.IsNotExist(statErr) {
			err = statErr
		}
	}
	if err != nil {
		report.check("dag_readiness", nil, err)
		return
	}
	result := gates.ValidateDAGReadiness(nodes, archived, false)
	if !result.Passed {
		err = errors.New("backlog DAG failed readiness validation")
	}
	report.check("dag_readiness", result, err)
	if shipment != "" {
		_, check := gates.EvaluateShipmentSequencingAndReadiness(workspace, shipment, "pre_claim")
		report.check("shipment_readiness", check, topologyCheckError(check))
	}
}

func stageBacklogCandidatesAbsent(workspace string) bool {
	for _, name := range backlogroot.CandidateNames {
		if _, err := os.Lstat(filepath.Join(workspace, name)); !os.IsNotExist(err) {
			return false
		}
	}
	return true
}

func stageCheckPlan(workspace, planPath string) error {
	raw, _, err := safefs.ReadContainedReviewFile(workspace, planPath, 1<<20)
	if err != nil {
		return err
	}
	plan, _, err := gates.ParsePlanUnitCadenceGraph(raw)
	if err != nil {
		return err
	}
	plan.Phase = gates.CadencePhasePreApproval
	_, err = gates.SimulatePlanCadenceCompatibility(plan)
	return err
}

func topologyCheckError(check gates.TopologyCheck) error {
	if check.Status == "pass" || check.Status == "passed" {
		return nil
	}
	return fmt.Errorf("%s: %s", check.Token, check.Message)
}
