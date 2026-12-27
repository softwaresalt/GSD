package filebudget

import "testing"

func TestRecordDigestIgnoresOnlyOfficialArchivalMetadata(t *testing.T) {
	queue := "---\nid: 9.001-T\nartifact_type: task\nstatus: done\nupdated_at: old\n---\n\n## File Budget\n- value.go\n"
	archive := "---\nupdated_at: new\narchived_from: .backlogit/queue/9.001-T.md\narchived_at: now\narchived_status: done\nstatus: archived\nartifact_type: task\nid: 9.001-T\n---\n\n## File Budget\n- value.go\n"
	if RecordDigest([]byte(queue)) != RecordDigest([]byte(archive)) {
		t.Fatal("official archival metadata changed historical task digest")
	}
	changed := "---\nupdated_at: new\narchived_from: .backlogit/queue/9.001-T.md\narchived_at: now\narchived_status: done\nstatus: archived\nartifact_type: task\nid: 9.001-T\n---\n\n## File Budget\n- other.go\n"
	if RecordDigest([]byte(queue)) == RecordDigest([]byte(changed)) {
		t.Fatal("archived task content change was hidden")
	}
}
