package checkpoint

import "strings"

// BacklogitTools is the enumerated backlogit MCP tool set granted to the agent
// surfaces (Stage/Ship frontmatter) and to the backlogit server entry of
// .mcp.json. It deliberately EXCLUDES the raw `backlogit_create_checkpoint`:
// checkpoints are created only through the guarded adapter `gsd checkpoint
// create`. Narrowing one declaration without the other would leave the raw tool
// reachable through the surface that was not narrowed, so the structural tests
// assert every declaration against this single list.
var BacklogitTools = []string{
	"backlogit_abandon_checkpoint", "backlogit_ack_hook_events", "backlogit_add_dependency", "backlogit_add_link",
	"backlogit_add_to_shipment", "backlogit_adopt_item", "backlogit_append_comment", "backlogit_archive_item",
	"backlogit_block_shipment", "backlogit_claim_shipment", "backlogit_cleanup_checkpoints",
	"backlogit_correct_stash_provenance", "backlogit_create_item", "backlogit_create_shipment", "backlogit_delete_item",
	"backlogit_deliberate", "backlogit_dispose_shipment", "backlogit_docs_classify", "backlogit_docs_lint",
	"backlogit_docs_migrate", "backlogit_docs_scope", "backlogit_doctor", "backlogit_export_command_map",
	"backlogit_fetch_stash", "backlogit_get_checkpoint", "backlogit_get_dependencies", "backlogit_get_item",
	"backlogit_get_links", "backlogit_get_metadata_catalog", "backlogit_get_queue", "backlogit_get_shipment",
	"backlogit_get_version", "backlogit_get_wit_metadata", "backlogit_harvest_stash", "backlogit_list_checkpoints",
	"backlogit_list_items", "backlogit_list_shipments", "backlogit_list_templates", "backlogit_list_types",
	"backlogit_log_telemetry", "backlogit_merge_sync", "backlogit_move_item", "backlogit_normalize_blocked_shipment",
	"backlogit_poll_hook_events", "backlogit_quarantine_checkpoint", "backlogit_query_sql",
	"backlogit_reconcile_archived_lifecycle", "backlogit_remove_dependency", "backlogit_remove_link",
	"backlogit_resolve_checkpoint", "backlogit_return_blocked", "backlogit_save_memory", "backlogit_search_items",
	"backlogit_ship_shipment", "backlogit_stash", "backlogit_stash_archive", "backlogit_stash_edit", "backlogit_stash_get",
	"backlogit_stash_remove", "backlogit_sync_index", "backlogit_telemetry_harvest", "backlogit_track_commit",
	"backlogit_unblock_shipment", "backlogit_update_item",
}

// RawCreateTool is the raw tool no agent surface may declare.
const RawCreateTool = "backlogit_create_checkpoint"

// BacklogitToolDeclarations renders BacklogitTools as agent frontmatter
// entries (`backlogit/<tool>`), comma-separated.
func BacklogitToolDeclarations() string {
	decls := make([]string, len(BacklogitTools))
	for i, t := range BacklogitTools {
		decls[i] = "backlogit/" + t
	}
	return strings.Join(decls, ", ")
}
