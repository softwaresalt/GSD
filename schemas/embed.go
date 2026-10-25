// Package schemas exposes schema files that Go code must validate against
// without depending on a resolvable gsd home.
package schemas

import _ "embed"

// HarnessResolution100 is schemas/harness-resolution/1.0.0.schema.json.
//
//go:embed harness-resolution/1.0.0.schema.json
var HarnessResolution100 []byte
