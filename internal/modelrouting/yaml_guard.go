package modelrouting

import (
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// YAML guard constants.
const (
	RoutingKey  = "model_routing"
	FindingCode = "ROUTING_ANCHOR_UNSUPPORTED"
)

var semverDigitsRe = regexp.MustCompile(`^\d+(\.\d+)*$`)

// YamlGuardResult holds the findings of CheckModelRoutingYAML.
type YamlGuardResult struct {
	Errors     []string
	Warnings   []string
	ParseError *string
}

// IsEnforced returns true unless the declared schema_version is parsable and below 1.2.0.
func IsEnforced(schemaVersion *string) bool {
	if schemaVersion == nil {
		return true
	}
	trimmed := strings.TrimSpace(*schemaVersion)
	if !semverDigitsRe.MatchString(trimmed) {
		return true
	}
	parts := strings.Split(trimmed, ".")
	nums := [3]int{0, 0, 0}
	for i := 0; i < len(parts) && i < 3; i++ {
		n, err := strconv.Atoi(parts[i])
		if err != nil {
			return true
		}
		nums[i] = n
	}
	if nums[0] != 1 {
		return nums[0] > 1
	}
	if nums[1] != 2 {
		return nums[1] > 2
	}
	return nums[2] >= 0
}

func isMergeKeyNode(node *yaml.Node) bool {
	if node.Kind != yaml.ScalarNode {
		return false
	}
	if node.Tag == "!!merge" || node.Tag == "tag:yaml.org,2002:merge" {
		return true
	}
	return (node.Tag == "" || node.Tag == "!!str") && node.Style == 0 && node.Value == "<<"
}

// CheckModelRoutingYAML scans raw YAML text for anchors, aliases, and merge keys under model_routing.
func CheckModelRoutingYAML(rawText string, schemaVersion *string) YamlGuardResult {
	findings, parseErr := scanModelRoutingYAML(rawText)
	if findings == nil {
		findings = []string{}
	}
	if IsEnforced(schemaVersion) {
		return YamlGuardResult{
			Errors:     findings,
			Warnings:   []string{},
			ParseError: parseErr,
		}
	}
	return YamlGuardResult{
		Errors:     []string{},
		Warnings:   findings,
		ParseError: parseErr,
	}
}

func scanModelRoutingYAML(rawText string) ([]string, *string) {
	var findings []string
	dec := yaml.NewDecoder(strings.NewReader(rawText))
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if err == io.EOF {
			break
		}
		if err != nil {
			lines := strings.Split(strings.TrimSpace(err.Error()), "\n")
			msg := lines[0]
			return findings, &msg
		}
		if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
			scanRootDocument(doc.Content[0], &findings)
		}
	}
	return findings, nil
}

func flagFinding(findings *[]string, kind string, line int) {
	*findings = append(*findings, fmt.Sprintf("%s: %s at line %d", FindingCode, kind, line))
}

func scanRootDocument(root *yaml.Node, findings *[]string) {
	if root.Kind != yaml.MappingNode {
		return
	}
	routingAnchors := make(map[string]bool)
	mergeAnchors := make(map[string]bool)

	for i := 0; i+1 < len(root.Content); i += 2 {
		kNode := root.Content[i]
		vNode := root.Content[i+1]

		if kNode.Kind == yaml.ScalarNode && kNode.Value == RoutingKey && kNode.Anchor != "" {
			routingAnchors[kNode.Anchor] = true
		}
		aliasedRoutingKey := kNode.Kind == yaml.AliasNode && kNode.Alias != nil && routingAnchors[kNode.Alias.Anchor]

		if isMergeKeyNode(kNode) && kNode.Anchor != "" {
			mergeAnchors[kNode.Anchor] = true
		}
		aliasedMergeKey := kNode.Kind == yaml.AliasNode && kNode.Alias != nil && mergeAnchors[kNode.Alias.Anchor]

		isTarget := (kNode.Kind == yaml.ScalarNode && kNode.Value == RoutingKey) || aliasedRoutingKey || aliasedMergeKey

		if aliasedRoutingKey {
			flagFinding(findings, "alias", kNode.Line)
		}
		if aliasedMergeKey {
			flagFinding(findings, "merge_key", kNode.Line)
		}
		if isMergeKeyNode(kNode) {
			flagFinding(findings, "merge_key", kNode.Line)
		}

		if isTarget {
			scanInsideTarget(vNode, false, findings)
		} else {
			collectAnchorsOutsideTarget(kNode, routingAnchors, mergeAnchors)
			collectAnchorsOutsideTarget(vNode, routingAnchors, mergeAnchors)
		}
	}
}

func collectAnchorsOutsideTarget(node *yaml.Node, routingAnchors, mergeAnchors map[string]bool) {
	if node == nil {
		return
	}
	if node.Kind == yaml.ScalarNode && node.Value == RoutingKey && node.Anchor != "" {
		routingAnchors[node.Anchor] = true
	}
	if isMergeKeyNode(node) && node.Anchor != "" {
		mergeAnchors[node.Anchor] = true
	}
	for _, child := range node.Content {
		collectAnchorsOutsideTarget(child, routingAnchors, mergeAnchors)
	}
}

func scanInsideTarget(node *yaml.Node, isKey bool, findings *[]string) {
	if node == nil {
		return
	}
	if node.Kind == yaml.AliasNode {
		flagFinding(findings, "alias", node.Line)
		return
	}
	if node.Anchor != "" {
		flagFinding(findings, "anchor", node.Line)
	}
	if isKey && isMergeKeyNode(node) {
		flagFinding(findings, "merge_key", node.Line)
	}
	switch node.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			scanInsideTarget(node.Content[i], true, findings)
			scanInsideTarget(node.Content[i+1], false, findings)
		}
	case yaml.SequenceNode:
		for _, child := range node.Content {
			scanInsideTarget(child, false, findings)
		}
	}
}
