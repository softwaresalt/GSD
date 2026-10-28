package checkpoint

// Inventory is the typed inventory of every checkpoint producer surface. A
// producer is a marked, inventoried surface: a document that merely names the
// raw create operation in order to forbid it is never a producer.
type InventoryEntry struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	RawAllowed bool     `json:"raw_allowed"`
	Surfaces   []string `json:"surfaces"`
}

// Inventory is schemas/checkpoint-producer-inventory.json.
type Inventory struct {
	SchemaVersion int              `json:"schema_version"`
	Entries       []InventoryEntry `json:"entries"`
}

// Marker is one bounded machine marker found at a producer site.
type Marker struct {
	ID      string
	Via     string // "adapter" or "raw"
	Surface string // slash-separated path relative to the workspace root
}

// Violation codes.
const (
	ViolationMarkerWithoutEntry   = "MARKER_WITHOUT_ENTRY"
	ViolationEntryWithoutMarker   = "ENTRY_WITHOUT_MARKER"
	ViolationSurfaceMismatch      = "SURFACE_MISMATCH"
	ViolationRawAllowedCount      = "RAW_ALLOWED_COUNT"
	ViolationRawAllowedNotAdapter = "RAW_ALLOWED_NOT_ADAPTER"
	ViolationMarkerMalformed      = "MARKER_MALFORMED"
	ViolationProhibitedRaw        = "PROHIBITED_RAW_PRODUCER"
	ViolationDuplicateEntry       = "DUPLICATE_ENTRY"
)

// Violation is one verifier finding.
type Violation struct {
	Code    string `json:"code"`
	ID      string `json:"id,omitempty"`
	Surface string `json:"surface,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

// VerifyOptions toggles the prohibition assertion. It is OFF in the inert
// build-out and switched on by the atomic activation.
type VerifyOptions struct {
	EnforceProhibition bool
}

// InventoryPath is the workspace-relative inventory location.
const InventoryPath = "schemas/checkpoint-producer-inventory.json"

// DefaultScanRoots are the workspace-relative trees searched for markers.
var DefaultScanRoots = []string{"internal/checkpoint", "templates/agents", ".github/agents"}

// LoadInventory reads and shape-validates the inventory.
//
// RED-phase structural stub (172.014-T); implemented by 172.015-T.
func LoadInventory(path string) (Inventory, error) {
	panic("not implemented:LoadInventory")
}

// DiscoverMarkers finds bounded markers under scanRoots (relative to root).
// Malformed marker-looking lines are reported as MARKER_MALFORMED violations.
func DiscoverMarkers(root string, scanRoots []string) ([]Marker, []Violation, error) {
	panic("not implemented:DiscoverMarkers")
}

// VerifyInventory reconciles markers against inventory entries as a bijection.
func VerifyInventory(inv Inventory, markers []Marker, opts VerifyOptions) []Violation {
	panic("not implemented:VerifyInventory")
}

// VerifyWorkspace loads the inventory, discovers markers over DefaultScanRoots
// and reconciles them.
func VerifyWorkspace(root string, opts VerifyOptions) ([]Violation, error) {
	panic("not implemented:VerifyWorkspace")
}
