// Package artifactschema holds GSD's handling of Backlogit's artifact_schema stamp.
package artifactschema

// DropDefault removes an artifact_schema of 1 from decoded frontmatter. Schema 1
// is what an unstamped record means, so adding the stamp is not a metadata change.
func DropDefault(fields map[string]any) {
	if version, ok := fields["artifact_schema"].(int); ok && version == 1 {
		delete(fields, "artifact_schema")
	}
}
