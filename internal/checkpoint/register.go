package checkpoint

import "github.com/softwaresalt/GSD/internal/ops"

// init registers the guarded checkpoint operations on the default registry
// wherever this package is linked, so every binary and test that can reach the
// operations sees one registry. checkpoint/create and checkpoint/amend are
// CLI-only (MCP:false); checkpoint/scan is projected over MCP, so the .mcp.json
// "gsd" tools list must equal ops.DefaultRegistry().ProjectionAllowlist().
func init() {
	for _, spec := range []ops.OperationSpec{CreateSpec(), ScanSpec()} {
		if err := ops.DefaultRegistry().Register(spec); err != nil {
			panic(err)
		}
	}
	if _, ok := ops.DefaultRegistry().Get("checkpoint", "amend"); !ok {
		if err := ops.DefaultRegistry().Register(AmendSpec()); err != nil {
			panic(err)
		}
	}
}
