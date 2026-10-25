package modelrouting

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Site registry constants.
const (
	AgentFileSuffix     = ".agent.md"
	ReasonPathUnusable  = "template-path-unusable"
	ReasonUnreadable    = "template-unreadable"
	ReasonNoTier        = "no-tier-placeholder"
	ReasonAmbiguousTier = "ambiguous-tier"
)

// PipelineAgentIDs lists the pipeline agent IDs excluded from the subagent site registry.
var PipelineAgentIDs = map[string]bool{
	"_orchestrator": true,
	"_stage":        true,
	"_ship":         true,
}

var (
	frontmatterBlockRe = regexp.MustCompile(`(?s)\A(?:\xef\xbb\xbf)?---[ \t]*\r?\n(.*?)\r?\n---[ \t]*(?:\r?\n|\z)`)
	tierFamilyVarRe    = regexp.MustCompile(`\{\{\s*TIER_(\d+)_FAMILY\s*\}\}`)
)

// SiteRegistry holds the enumerated agent:<id> sites and their provenance status.
type SiteRegistry struct {
	Sites      map[string]SiteSpec
	Orphans    []string
	Conflicts  []string
	Unresolved map[string]string
}

// ReadTemplateBytes is the injectable seam for reading template sources.
var ReadTemplateBytes = os.ReadFile

// DeriveTemplateDefaultTier parses a template's frontmatter for its {{TIER_<N>_FAMILY}} variable.
func DeriveTemplateDefaultTier(text string) (*string, *string) {
	m := frontmatterBlockRe.FindStringSubmatch(text)
	var nums []string
	if m != nil {
		seen := make(map[string]bool)
		for _, sub := range tierFamilyVarRe.FindAllStringSubmatch(m[1], -1) {
			if !seen[sub[1]] {
				seen[sub[1]] = true
				nums = append(nums, sub[1])
			}
		}
		sort.Strings(nums)
	}
	if len(nums) == 0 {
		r := ReasonNoTier
		return nil, &r
	}
	if len(nums) > 1 {
		r := ReasonAmbiguousTier
		return nil, &r
	}
	n, err := strconv.Atoi(nums[0])
	if err != nil {
		r := ReasonNoTier
		return nil, &r
	}
	tier := fmt.Sprintf("tier%d", n)
	return &tier, nil
}

// TemplateDefaultTierFromPath reads sourcePath and derives its default tier.
func TemplateDefaultTierFromPath(sourcePath string) (*string, *string) {
	if sourcePath == "" {
		r := ReasonPathUnusable
		return nil, &r
	}
	raw, err := ReadTemplateBytes(sourcePath)
	if err != nil || !utf8.Valid(raw) {
		r := ReasonUnreadable
		return nil, &r
	}
	return DeriveTemplateDefaultTier(string(raw))
}

// SiteIDFromRel extracts the agent site ID from a relative agent path.
func SiteIDFromRel(rel string) string {
	idx := strings.LastIndex(rel, "/")
	base := rel
	if idx >= 0 {
		base = rel[idx+1:]
	}
	return strings.TrimSuffix(base, AgentFileSuffix)
}
