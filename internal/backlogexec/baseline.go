package backlogexec

import (
	"fmt"
	"strings"
)

// CloseVersion and CloseCommit identify the Backlogit release exercised by the
// GSD shipment-close integration suite. Upgrades require a tested pair.
const (
	CloseVersion = "1.13.0"
	CloseCommit  = "5d47e8d"
)

// VerifyCloseBaseline rejects untested engine versions and source revisions.
func VerifyCloseBaseline(version, commit string) error {
	if strings.TrimPrefix(strings.TrimSpace(version), "v") != CloseVersion ||
		strings.TrimSpace(commit) != CloseCommit {
		return fmt.Errorf("shipment close requires workspace Backlogit v%s (%s); found %q (%q)", CloseVersion, CloseCommit, version, commit)
	}
	return nil
}
