package testgraph

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/review"
)

const (
	maxEngramImpactOutputBytes = 1 << 20
	maxEngramImpactNodes       = 100
	maxEngramImpactSymbols     = 100
)

var engramImpactExec = procexec.ExecFixedArgv

type engramFirstImpactProvider struct{}

// NewEngramFirstImpactProvider returns the Engram-first review impact provider.
func NewEngramFirstImpactProvider() review.ImpactProvider {
	return engramFirstImpactProvider{}
}

func (engramFirstImpactProvider) ResolveImpact(
	ctx context.Context,
	workspace string,
	baseOID string,
	headOID string,
	deltaPaths []string,
) (review.ImpactNeighborhood, error) {
	if ctx == nil {
		return review.ImpactNeighborhood{}, errors.New("engram impact: nil context")
	}
	root, paths, err := prepareEngramImpactInputs(workspace, baseOID, headOID, deltaPaths)
	if err != nil {
		return review.ImpactNeighborhood{}, err
	}

	fallback := func() (review.ImpactNeighborhood, error) {
		return resolveTestgraphFallback(root, baseOID, paths)
	}
	if err := requireCommittedEngramHead(ctx, root, headOID); err != nil {
		return fallback()
	}
	changedSymbols, exportedChange, err := engramChangedExportedSymbolBindings(ctx, root, baseOID, headOID, paths)
	if err != nil {
		return fallback()
	}
	if len(changedSymbols) == 0 {
		return fallback()
	}
	for _, binding := range changedSymbols {
		if isReceiverQualifiedEngramSymbol(binding.Name) {
			return fallback()
		}
	}
	status, err := runEngramJSON(ctx, root, "workspace-status", "--json")
	if err != nil || !engramStatusFresh(root, status) {
		return fallback()
	}

	depth := 1
	if exportedChange {
		depth = 3
	}
	impact := review.ImpactNeighborhood{
		Source:            "engram",
		SymbolLevelProven: true,
		ChangedPaths:      append([]string(nil), paths...),
		DeltaPaths:        append([]string(nil), paths...),
		AffectedFiles:     append([]string(nil), paths...),
	}
	for _, binding := range changedSymbols {
		symbol := binding.Name
		result, runErr := runEngramJSON(
			ctx,
			root,
			"map-code",
			"--json",
			"--depth",
			strconv.Itoa(depth),
			"--",
			symbol,
		)
		if runErr != nil {
			return fallback()
		}
		if !engramResultProvesSymbol(result, symbol, binding.Paths) {
			return fallback()
		}
		mergeEngramMappedImpact(&impact, result)
		rootID := engramResultRootID(result)
		if rootID == "" {
			return fallback()
		}
		directCallers, runErr := runEngramJSON(
			ctx,
			root,
			"query-graph",
			"--json",
			"--operation",
			"neighborhood",
			"--root",
			rootID,
			"--direction",
			"incoming",
			"--max-depth",
			"1",
			"--max-nodes",
			strconv.Itoa(maxEngramImpactNodes),
			"--edge-types",
			"calls",
		)
		if runErr != nil {
			return fallback()
		}
		if !mergeEngramGraphImpact(&impact, directCallers, true) {
			return fallback()
		}
		if depth > 1 {
			transitive, runErr := runEngramJSON(
				ctx,
				root,
				"query-graph",
				"--json",
				"--operation",
				"neighborhood",
				"--root",
				rootID,
				"--direction",
				"incoming",
				"--max-depth",
				strconv.Itoa(depth),
				"--max-nodes",
				strconv.Itoa(maxEngramImpactNodes),
				"--edge-types",
				"calls",
			)
			if runErr != nil {
				return fallback()
			}
			if !mergeEngramGraphImpact(&impact, transitive, false) {
				return fallback()
			}
		}
	}
	return normalizeEngramImpact(impact), nil
}

func isReceiverQualifiedEngramSymbol(symbol string) bool {
	dot := strings.Index(symbol, ".")
	return dot > 0 && dot < len(symbol)-1
}

func prepareEngramImpactInputs(
	workspace string,
	baseOID string,
	headOID string,
	deltaPaths []string,
) (string, []string, error) {
	root, err := filepath.Abs(workspace)
	if err != nil {
		return "", nil, fmt.Errorf("engram impact: resolve workspace: %w", err)
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", nil, fmt.Errorf("engram impact: resolve workspace symlinks: %w", err)
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return "", nil, fmt.Errorf("engram impact: workspace is not a directory: %s", root)
	}
	if !validGitOID(baseOID) || !validGitOID(headOID) {
		return "", nil, errors.New("engram impact: base and head must be full lowercase commit OIDs")
	}

	paths := make([]string, 0, len(deltaPaths))
	seen := make(map[string]bool, len(deltaPaths))
	for _, raw := range deltaPaths {
		name, err := validateEngramDeltaPath(raw)
		if err != nil {
			return "", nil, err
		}
		if !seen[name] {
			seen[name] = true
			paths = append(paths, name)
		}
	}
	sort.Strings(paths)
	return root, paths, nil
}

func validateEngramDeltaPath(raw string) (string, error) {
	if raw == "" || raw != strings.TrimSpace(raw) || strings.HasPrefix(raw, "-") {
		return "", fmt.Errorf("engram impact: unsafe option-like delta path %q", raw)
	}
	if len(raw) > 4096 || strings.Contains(raw, `\`) || strings.Contains(raw, ":") ||
		strings.ContainsRune(raw, 0) || path.IsAbs(raw) {
		return "", fmt.Errorf("engram impact: unsafe delta path %q", raw)
	}
	name := path.Clean(raw)
	if name == "." || name != raw || name == ".." || strings.HasPrefix(name, "../") {
		return "", fmt.Errorf("engram impact: delta path %q is not clean and relative", raw)
	}
	for _, component := range strings.Split(name, "/") {
		if component == "" || component == "." || component == ".." || strings.HasPrefix(component, "-") {
			return "", fmt.Errorf("engram impact: unsafe delta path %q", raw)
		}
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return "", fmt.Errorf("engram impact: unsafe delta path %q", raw)
		}
	}
	return name, nil
}

func requireCommittedEngramHead(ctx context.Context, root, headOID string) error {
	result, err := engramImpactExec(ctx, procexec.ExecSpec{
		Allowlist:      []string{"git"},
		Argv:           []string{"git", "--no-optional-locks", "rev-parse", "--verify", "HEAD^{commit}"},
		Dir:            root,
		Env:            sanitizedEngramEnvironment(root),
		MaxOutputBytes: 64 << 10,
		WorkspaceRoot:  root,
	})
	if err != nil {
		return fmt.Errorf("engram impact: verify HEAD: %w", err)
	}
	if result.ExitCode != 0 {
		return fmt.Errorf("engram impact: verify HEAD exited %d", result.ExitCode)
	}
	current := strings.TrimSpace(string(result.Stdout))
	if current != headOID {
		return fmt.Errorf("engram impact: HEAD %s does not match requested %s", current, headOID)
	}
	return nil
}

func runEngramJSON(ctx context.Context, root string, command string, args ...string) (json.RawMessage, error) {
	exe := filepath.Join(root, ".bin", "engram")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	argv := append([]string{exe, command}, args...)
	result, err := engramImpactExec(ctx, procexec.ExecSpec{
		Allowlist:      []string{exe},
		Argv:           argv,
		Dir:            root,
		Env:            sanitizedEngramEnvironment(root),
		MaxOutputBytes: maxEngramImpactOutputBytes,
		WorkspaceRoot:  root,
	})
	if err != nil {
		return nil, fmt.Errorf("engram impact: %s: %w", command, err)
	}
	if result.ExitCode != 0 {
		return nil, fmt.Errorf("engram impact: %s exited %d", command, result.ExitCode)
	}
	return decodeEngramRPCResult(result.Stdout)
}

func decodeEngramRPCResult(raw []byte) (json.RawMessage, error) {
	var response struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Message string `json:"message"`
			Code    int    `json:"code"`
		} `json:"error"`
	}
	trimmed := bytes.TrimSpace(raw)
	if err := json.Unmarshal(trimmed, &response); err != nil {
		return nil, fmt.Errorf("engram impact: decode JSON-RPC: %w", err)
	}
	if response.Error != nil {
		return nil, fmt.Errorf("engram impact: JSON-RPC error %d: %s", response.Error.Code, response.Error.Message)
	}
	if len(response.Result) == 0 || bytes.Equal(response.Result, []byte("null")) {
		return nil, errors.New("engram impact: JSON-RPC result is missing")
	}
	return response.Result, nil
}

func sanitizedEngramEnvironment(root string) []string {
	env := []string{
		"ENGRAM_WORKSPACE=" + root,
		"PATH=" + filepath.Join(root, ".bin"),
		"HOME=" + root,
		"USERPROFILE=" + root,
		"XDG_CONFIG_HOME=" + filepath.Join(root, ".gsd", "runtime"),
		"XDG_CACHE_HOME=" + filepath.Join(root, ".gsd", "runtime"),
		"ENGRAM_CLI_TIMEOUT=30",
		"NO_COLOR=1",
		"CI=1",
	}
	for _, key := range []string{"SystemRoot", "SYSTEMROOT", "WINDIR", "PATHEXT"} {
		if value, ok := os.LookupEnv(key); ok && value != "" {
			env = append(env, key+"="+value)
		}
	}
	return env
}

func engramStatusFresh(root string, raw json.RawMessage) bool {
	var status struct {
		Path       string `json:"path"`
		StaleFiles bool   `json:"stale_files"`
		ScanStatus struct {
			Running bool `json:"running"`
		} `json:"scan_status"`
		ScanState string `json:"scan_state"`
	}
	if json.Unmarshal(raw, &status) != nil || status.StaleFiles || status.ScanStatus.Running {
		return false
	}
	if status.ScanState != "" && !strings.EqualFold(status.ScanState, "complete") {
		return false
	}
	if strings.TrimSpace(status.Path) == "" {
		return false
	}
	statusPath, err := filepath.Abs(status.Path)
	if err != nil {
		return false
	}
	return sameEngramPath(statusPath, root)
}

func sameEngramPath(left, right string) bool {
	left = filepath.Clean(left)
	right = filepath.Clean(right)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(left, right)
	}
	return left == right
}

func engramChangedExportedSymbols(
	ctx context.Context,
	root string,
	baseOID string,
	headOID string,
	paths []string,
) ([]string, bool, error) {
	bindings, exportedChange, err := engramChangedExportedSymbolBindings(ctx, root, baseOID, headOID, paths)
	if err != nil {
		return nil, false, err
	}
	symbols := make([]string, 0, len(bindings))
	for _, binding := range bindings {
		symbols = append(symbols, binding.Name)
	}
	return symbols, exportedChange, nil
}

type engramChangedSymbolBinding struct {
	Name  string
	Paths []string
}

func engramChangedExportedSymbolBindings(
	ctx context.Context,
	root string,
	baseOID string,
	headOID string,
	paths []string,
) ([]engramChangedSymbolBinding, bool, error) {
	changedSymbols := map[string]map[string]bool{}
	exportedChange := false
	for _, repoPath := range paths {
		if strings.ToLower(path.Ext(repoPath)) != ".go" {
			continue
		}
		baseBlob, baseExists, err := readEngramGitBlob(ctx, root, baseOID, repoPath)
		if err != nil {
			return nil, false, err
		}
		headBlob, headExists, err := readEngramGitBlob(ctx, root, headOID, repoPath)
		if err != nil {
			return nil, false, err
		}
		baseExports, err := parseExportedGoSymbols(repoPath, baseBlob, baseExists)
		if err != nil {
			return nil, false, err
		}
		headExports, err := parseExportedGoSymbols(repoPath, headBlob, headExists)
		if err != nil {
			return nil, false, err
		}
		for name := range unionExportedGoSymbols(baseExports, headExports) {
			if changedSymbols[name] == nil {
				changedSymbols[name] = map[string]bool{}
			}
			changedSymbols[name][repoPath] = true
		}
		if !mapsEqual(baseExports, headExports) {
			exportedChange = true
		}
	}
	bindings := make([]engramChangedSymbolBinding, 0, len(changedSymbols))
	for symbol, symbolPaths := range changedSymbols {
		names := make([]string, 0, len(symbolPaths))
		for name := range symbolPaths {
			names = append(names, name)
		}
		sort.Strings(names)
		bindings = append(bindings, engramChangedSymbolBinding{Name: symbol, Paths: names})
	}
	if len(bindings) > maxEngramImpactSymbols {
		return nil, false, fmt.Errorf("engram impact: %d exported symbols exceed limit %d", len(bindings), maxEngramImpactSymbols)
	}
	sort.Slice(bindings, func(i, j int) bool { return bindings[i].Name < bindings[j].Name })
	return bindings, exportedChange, nil
}

func readEngramGitBlob(
	ctx context.Context,
	root string,
	oid string,
	repoPath string,
) ([]byte, bool, error) {
	result, err := engramImpactExec(ctx, procexec.ExecSpec{
		Allowlist:      []string{"git"},
		Argv:           []string{"git", "--no-optional-locks", "show", "--no-textconv", oid + ":" + repoPath},
		Dir:            root,
		Env:            sanitizedEngramEnvironment(root),
		MaxOutputBytes: maxEngramImpactOutputBytes,
		WorkspaceRoot:  root,
	})
	if err != nil {
		return nil, false, fmt.Errorf("engram impact: read %s at %s: %w", repoPath, oid, err)
	}
	if result.ExitCode != 0 {
		return nil, false, nil
	}
	return append([]byte(nil), result.Stdout...), true, nil
}

func parseExportedGoSymbols(filename string, raw []byte, exists bool) (map[string]string, error) {
	out := map[string]string{}
	if !exists {
		return out, nil
	}
	file, err := parser.ParseFile(token.NewFileSet(), filename, raw, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("engram impact: parse %s: %w", filename, err)
	}
	for _, decl := range file.Decls {
		switch typed := decl.(type) {
		case *ast.FuncDecl:
			if !ast.IsExported(typed.Name.Name) {
				continue
			}
			var rendered bytes.Buffer
			if err := format.Node(&rendered, token.NewFileSet(), typed.Type); err != nil {
				return nil, fmt.Errorf("engram impact: format function %s: %w", typed.Name.Name, err)
			}
			receiver := ""
			if typed.Recv != nil {
				if len(typed.Recv.List) != 1 {
					return nil, fmt.Errorf("engram impact: invalid receiver for exported method %s", typed.Name.Name)
				}
				receiverNode, err := formatGoNode(typed.Recv.List[0].Type)
				if err != nil {
					return nil, err
				}
				receiver = "(" + receiverNode + ")"
			}
			key := typed.Name.Name
			if receiver != "" {
				key = receiver + "." + key
			}
			out[key] = rendered.String()
		case *ast.GenDecl:
			for _, spec := range typed.Specs {
				switch item := spec.(type) {
				case *ast.TypeSpec:
					if ast.IsExported(item.Name.Name) {
						value, err := formatGoNode(item)
						if err != nil {
							return nil, err
						}
						out[item.Name.Name] = value
					}
				case *ast.ValueSpec:
					for _, name := range item.Names {
						if !ast.IsExported(name.Name) {
							continue
						}
						value, err := formatGoNode(item)
						if err != nil {
							return nil, err
						}
						out[name.Name] = value
					}
				}
			}
		}
	}
	return out, nil
}

func formatGoNode(node ast.Node) (string, error) {
	var rendered bytes.Buffer
	if err := format.Node(&rendered, token.NewFileSet(), node); err != nil {
		return "", fmt.Errorf("engram impact: format exported declaration: %w", err)
	}
	return rendered.String(), nil
}

func mapsEqual(left, right map[string]string) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		if right[key] != value {
			return false
		}
	}
	return true
}

func unionExportedGoSymbols(left, right map[string]string) map[string]bool {
	out := make(map[string]bool, len(left)+len(right))
	for name := range left {
		out[name] = true
	}
	for name := range right {
		out[name] = true
	}
	return out
}

type engramImpactNode struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	FilePath string `json:"file_path"`
	Type     string `json:"type"`
	Kind     string `json:"kind"`
	From     string `json:"from"`
	To       string `json:"to"`
}

func mergeEngramMappedImpact(impact *review.ImpactNeighborhood, raw json.RawMessage) {
	var result struct {
		Source            string              `json:"source"`
		SymbolLevelProven bool                `json:"symbol_level_proven"`
		DirectCallers     []string            `json:"direct_callers"`
		Importers         []string            `json:"importers"`
		AffectedFiles     []string            `json:"affected_files"`
		Edges             []review.ImpactEdge `json:"edges"`
		Root              engramImpactNode    `json:"root"`
		Neighbors         []engramImpactNode  `json:"neighbors"`
		CodeNeighborhood  []engramImpactNode  `json:"code_neighborhood"`
		Symbol            engramImpactNode    `json:"symbol"`
	}
	if json.Unmarshal(raw, &result) != nil {
		return
	}
	impact.DirectCallers = append(impact.DirectCallers, result.DirectCallers...)
	impact.Importers = append(impact.Importers, result.Importers...)
	impact.AffectedFiles = append(impact.AffectedFiles, result.AffectedFiles...)
	impact.Edges = append(impact.Edges, result.Edges...)
	impact.AffectedFiles = append(impact.AffectedFiles, engramNodePaths(
		append(append([]engramImpactNode(nil), result.Neighbors...), result.CodeNeighborhood...),
	)...)
}

func mergeEngramGraphImpact(impact *review.ImpactNeighborhood, raw json.RawMessage, direct bool) bool {
	var result struct {
		Nodes *[]engramImpactNode `json:"nodes"`
		Edges *[]struct {
			From string `json:"from"`
			To   string `json:"to"`
			Type string `json:"type"`
		} `json:"edges"`
	}
	if json.Unmarshal(raw, &result) != nil || result.Nodes == nil || result.Edges == nil {
		return false
	}
	paths := engramNodePaths(*result.Nodes)
	if direct {
		impact.DirectCallers = append(impact.DirectCallers, paths...)
	}
	impact.Importers = append(impact.Importers, paths...)
	impact.AffectedFiles = append(impact.AffectedFiles, paths...)
	for _, edge := range *result.Edges {
		impact.Edges = append(impact.Edges, review.ImpactEdge{
			From: edge.From,
			To:   edge.To,
			Kind: edge.Type,
		})
	}
	return true
}

func engramResultRootID(raw json.RawMessage) string {
	var result struct {
		Root engramImpactNode `json:"root"`
	}
	if json.Unmarshal(raw, &result) != nil {
		return ""
	}
	return strings.TrimSpace(result.Root.ID)
}

func engramResultProvesSymbol(raw json.RawMessage, symbol string, changedPaths []string) bool {
	var result struct {
		Source            string           `json:"source"`
		SymbolLevelProven bool             `json:"symbol_level_proven"`
		Root              engramImpactNode `json:"root"`
		Symbol            engramImpactNode `json:"symbol"`
	}
	if json.Unmarshal(raw, &result) != nil || result.Source != "engram" || !result.SymbolLevelProven {
		return false
	}
	name := strings.TrimSpace(result.Root.Name)
	if name == "" {
		name = strings.TrimSpace(result.Symbol.Name)
	}
	filePath := strings.TrimSpace(result.Root.FilePath)
	if filePath == "" {
		filePath = strings.TrimSpace(result.Symbol.FilePath)
	}
	filePath = normalizeRelPath(filePath)
	return strings.TrimSpace(result.Root.ID) != "" &&
		name == symbol &&
		len(changedPaths) == 1 &&
		filePath == changedPaths[0]
}

func engramNodePaths(nodes []engramImpactNode) []string {
	out := make([]string, 0, len(nodes))
	for _, node := range nodes {
		name := strings.TrimSpace(node.FilePath)
		if name != "" && !strings.HasPrefix(name, "-") && path.Ext(strings.ToLower(name)) != "" {
			out = append(out, normalizeRelPath(name))
		}
	}
	return out
}

func normalizeEngramImpact(impact review.ImpactNeighborhood) review.ImpactNeighborhood {
	impact.ChangedPaths = safeEngramImpactPaths(impact.ChangedPaths)
	impact.DeltaPaths = safeEngramImpactPaths(impact.DeltaPaths)
	impact.DirectCallers = safeEngramImpactPaths(impact.DirectCallers)
	impact.Importers = safeEngramImpactPaths(impact.Importers)
	impact.AffectedFiles = safeEngramImpactPaths(append(impact.AffectedFiles, impact.DirectCallers...))
	impact.Edges = uniqueEngramEdges(impact.Edges)
	return impact
}

func safeEngramImpactPaths(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		name := normalizeRelPath(value)
		if valid, err := validateEngramDeltaPath(name); err == nil {
			out = append(out, valid)
		}
	}
	return uniqueSorted(out)
}

func uniqueEngramEdges(edges []review.ImpactEdge) []review.ImpactEdge {
	sort.Slice(edges, func(i, j int) bool {
		left := edges[i].From + "\x00" + edges[i].To + "\x00" + edges[i].Kind
		right := edges[j].From + "\x00" + edges[j].To + "\x00" + edges[j].Kind
		return left < right
	})
	return slices.CompactFunc(edges, func(left, right review.ImpactEdge) bool {
		return left == right
	})
}

func resolveTestgraphFallback(root, baseOID string, paths []string) (review.ImpactNeighborhood, error) {
	graph, err := Build(root, "impact-provider-fallback", baseOID)
	if err != nil {
		return review.ImpactNeighborhood{}, fmt.Errorf("engram impact fallback: build testgraph: %w", err)
	}
	selection := SelectImpacted(graph, paths, false, "")
	affected := append([]string(nil), paths...)
	directImporters := []string{}
	changedNodeSet := make(map[string]bool)
	for _, repoPath := range paths {
		nodeID := repoPath
		if graph.Language == "go" {
			nodeID = goNodeIDForDir(path.Dir(repoPath))
		}
		if nodeID != "" {
			changedNodeSet[nodeID] = true
		}
	}
	for _, nodeID := range selection.ImpactedNodes {
		node := graph.Nodes[nodeID]
		if node == nil {
			continue
		}
		affected = append(affected, node.Files...)
		affected = append(affected, node.TestFiles...)
		for _, dependent := range node.DependedBy {
			if _, changed := changedNodeSet[nodeID]; changed {
				if importer := graph.Nodes[dependent]; importer != nil {
					directImporters = append(directImporters, importer.Files...)
				}
			}
		}
	}
	return normalizeEngramImpact(review.ImpactNeighborhood{
		Source:            "testgraph_fallback",
		SymbolLevelProven: false,
		ChangedPaths:      append([]string(nil), paths...),
		DeltaPaths:        append([]string(nil), paths...),
		Importers:         directImporters,
		AffectedFiles:     append(affected, directImporters...),
	}), nil
}

func validGitOID(value string) bool {
	if len(value) != 40 {
		return false
	}
	for _, char := range value {
		if (char < '0' || char > '9') && (char < 'a' || char > 'f') {
			return false
		}
	}
	return true
}

var _ review.ImpactProvider = engramFirstImpactProvider{}
