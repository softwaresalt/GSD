// Package frontmatter implements the agent and skill frontmatter conformity contract (193-F / B1).
package frontmatter

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// Finding codes.
const (
	FMParseError            = "FM_PARSE_ERROR"
	FMMissingRequired       = "FM_MISSING_REQUIRED"
	FMForbiddenKey          = "FM_FORBIDDEN_KEY"
	FMBareModel             = "FM_BARE_MODEL"
	FMTypeInvalid           = "FM_TYPE_INVALID"
	FMUnresolvedPlaceholder = "FM_UNRESOLVED_PLACEHOLDER"
	FMPathEscape            = "FM_PATH_ESCAPE"
	FMUnknownKey            = "FM_UNKNOWN_KEY"
)

// Modes and profiles.
const (
	ModeTemplate  = "template"
	ModeInstalled = "installed"

	ProfileTierRouted = "tier-routed"

	BareModelKey       = "model"
	SkillNameMaxLength = 64
	sentinelPrefix     = "AHFMPLACEHOLDER"
	maxYAMLDepth       = 64
)

var (
	// ContextTierValues lists the valid resolved context_tier values.
	ContextTierValues = []string{"default", "long_context"}

	// TierKeys lists the tier-related frontmatter keys.
	TierKeys = []string{"max_subagent_tier", "subagent_depth"}

	// RouteValueKeys lists all route-value frontmatter keys.
	RouteValueKeys = []string{
		"model_family",
		"model_provider",
		"reasoning_effort",
		"context_tier",
		"anchor_review_family",
		"anchor_review_provider",
		"anchor_review_reasoning_effort",
		"alt_review_family",
		"alt_review_provider",
		"alt_review_reasoning_effort",
	}

	agentIdentityKeys       = []string{"name", "description"}
	agentBaseRouteKeys      = []string{"model_family", "model_provider", "reasoning_effort"}
	agentNonRoutingOptional = []string{"id", "maturity", "tools", "argument-hint", "handoffs", "target"}

	skillRequired = []string{"name", "description"}
	skillOptional = []string{"argument-hint", "input", "license", "compatibility", "metadata", "allowed-tools"}

	// SkillNamePattern validates skill frontmatter names.
	SkillNamePattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	placeholderToken = regexp.MustCompile(`\{\{\s*[A-Za-z_][A-Za-z0-9_.\-]*\s*\}\}`)
	placeholderAny   = regexp.MustCompile(`(?s)\{\{.*?\}\}`)
)

// RoutingKeys returns TierKeys union RouteValueKeys.
func RoutingKeys() map[string]bool {
	out := make(map[string]bool, len(TierKeys)+len(RouteValueKeys))
	for _, k := range TierKeys {
		out[k] = true
	}
	for _, k := range RouteValueKeys {
		out[k] = true
	}
	return out
}

// KeySets holds the required, optional, and forbidden top-level keys for one artifact kind.
type KeySets struct {
	Required  map[string]bool
	Optional  map[string]bool
	Forbidden map[string]bool
}

func toSet(items ...[]string) map[string]bool {
	out := make(map[string]bool)
	for _, slice := range items {
		for _, k := range slice {
			out[k] = true
		}
	}
	return out
}

// AgentKeySets returns the key sets for an agent profile, derived at call time.
func AgentKeySets(profile string) (KeySets, error) {
	routeValSet := toSet(RouteValueKeys)
	switch profile {
	case ProfileTierRouted:
		req := toSet(agentIdentityKeys, TierKeys, agentBaseRouteKeys)
		opt := toSet(agentNonRoutingOptional)
		for k := range routeValSet {
			if !req[k] {
				opt[k] = true
			}
		}
		forb := map[string]bool{BareModelKey: true}
		return KeySets{Required: req, Optional: opt, Forbidden: forb}, nil
	default:
		return KeySets{}, fmt.Errorf("unknown agent profile: %q", profile)
	}
}

// SkillKeySets returns the skill key sets, derived at call time.
func SkillKeySets() KeySets {
	req := toSet(skillRequired)
	opt := toSet(skillOptional)
	forb := RoutingKeys()
	forb[BareModelKey] = true
	return KeySets{Required: req, Optional: opt, Forbidden: forb}
}

// Finding represents one conformity finding. Key is "" for file-level findings.
type Finding struct {
	Code          string `json:"code"`
	Key           string `json:"key"`
	Message       string `json:"message"`
	Informational bool   `json:"informational"`
}

func makeFinding(code, key, message string) Finding {
	return Finding{
		Code:          code,
		Key:           key,
		Message:       message,
		Informational: code == FMUnknownKey,
	}
}

func sortFindings(findings []Finding) []Finding {
	sort.Slice(findings, func(i, j int) bool {
		if findings[i].Code != findings[j].Code {
			return findings[i].Code < findings[j].Code
		}
		return findings[i].Key < findings[j].Key
	})
	return findings
}

// HasBlockingFindings returns true when any finding is non-informational.
func HasBlockingFindings(findings []Finding) bool {
	for _, item := range findings {
		if !item.Informational {
			return true
		}
	}
	return false
}

// Validator validates a frontmatter field value and returns a problem string or "".
type Validator func(value any) string

func validateContextTier(value any) string {
	s, ok := value.(string)
	if !ok {
		return fmt.Sprintf("expected one of %v, got %T: %v", ContextTierValues, value, value)
	}
	for _, allowed := range ContextTierValues {
		if s == allowed {
			return ""
		}
	}
	return fmt.Sprintf("expected one of %v, got string: %q", ContextTierValues, s)
}

func validateNonEmptyString(value any) string {
	s, ok := value.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return fmt.Sprintf("expected a non-empty string, got %T: %v", value, value)
	}
	return ""
}

func validateString(value any) string {
	if _, ok := value.(string); !ok {
		return fmt.Sprintf("expected a string, got %T: %v", value, value)
	}
	return ""
}

func toStrictInt(value any) (int, bool) {
	switch v := value.(type) {
	case int:
		return v, true
	case int64:
		return int(v), true
	default:
		return 0, false
	}
}

func validateTierInt(value any) string {
	n, ok := toStrictInt(value)
	if !ok {
		return fmt.Sprintf("expected an integer 1-3, got %T: %v", value, value)
	}
	if n < 1 || n > 3 {
		return fmt.Sprintf("expected an integer 1-3, got %d", n)
	}
	return ""
}

func validateNonNegativeInt(value any) string {
	n, ok := toStrictInt(value)
	if !ok {
		return fmt.Sprintf("expected a non-negative integer, got %T: %v", value, value)
	}
	if n < 0 {
		return fmt.Sprintf("expected a non-negative integer, got %d", n)
	}
	return ""
}

// Validators maps known frontmatter keys to their validators.
var Validators = map[string]Validator{
	"name":                           validateNonEmptyString,
	"description":                    validateNonEmptyString,
	"max_subagent_tier":              validateTierInt,
	"subagent_depth":                 validateNonNegativeInt,
	"model_family":                   validateNonEmptyString,
	"model_provider":                 validateString,
	"reasoning_effort":               validateString,
	"anchor_review_family":           validateString,
	"anchor_review_provider":         validateString,
	"anchor_review_reasoning_effort": validateString,
	"alt_review_family":              validateString,
	"alt_review_provider":            validateString,
	"alt_review_reasoning_effort":    validateString,
	"context_tier":                   validateContextTier,
}

// ParsedFrontmatter is the result of ParseFrontmatter.
type ParsedFrontmatter struct {
	Data            map[string]any
	Mode            string
	PlaceholderKeys map[string]bool
	Error           *Finding
}

func validateMode(mode string) error {
	if mode != ModeTemplate && mode != ModeInstalled {
		return fmt.Errorf("unknown frontmatter mode: %q", mode)
	}
	return nil
}

func parseError(mode, reason string) ParsedFrontmatter {
	f := makeFinding(FMParseError, "", "frontmatter parse error: "+reason)
	return ParsedFrontmatter{
		Data:            nil,
		Mode:            mode,
		PlaceholderKeys: map[string]bool{},
		Error:           &f,
	}
}

func randomNonceHex() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// ParseFrontmatter parses the leading YAML frontmatter block deterministically.
func ParseFrontmatter(raw []byte, mode string) ParsedFrontmatter {
	if err := validateMode(mode); err != nil {
		return parseError(mode, err.Error())
	}
	if !utf8.Valid(raw) {
		return parseError(mode, "undecodable (not UTF-8)")
	}
	text := string(raw)
	text = strings.TrimPrefix(text, "\ufeff")
	text = strings.ReplaceAll(text, "\r\n", "\n")

	lines := strings.Split(text, "\n")
	if len(lines) == 0 || strings.TrimRight(lines[0], " \t") != "---" {
		return parseError(mode, "missing opening '---' delimiter on the first line")
	}
	closingIndex := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimRight(lines[i], " \t") == "---" {
			closingIndex = i
			break
		}
	}
	if closingIndex < 0 {
		return parseError(mode, "unclosed frontmatter (no closing '---' line)")
	}

	block := strings.Join(lines[1:closingIndex], "\n")
	var tokens []string
	tokenIndex := make(map[string]int)
	nonce := sentinelPrefix + randomNonceHex() + "N"
	for strings.Contains(block, nonce) {
		nonce = sentinelPrefix + randomNonceHex() + "N"
	}
	sentinelPattern := regexp.MustCompile(regexp.QuoteMeta(nonce) + `(\d+)X`)

	substituted := placeholderToken.ReplaceAllStringFunc(block, func(match string) string {
		idx, ok := tokenIndex[match]
		if !ok {
			idx = len(tokens)
			tokens = append(tokens, match)
			tokenIndex[match] = idx
		}
		return fmt.Sprintf("%s%dX", nonce, idx)
	})

	var rootNode yaml.Node
	if err := yaml.Unmarshal([]byte(substituted), &rootNode); err != nil {
		return parseError(mode, "invalid YAML: "+err.Error())
	}

	if rootNode.Kind == 0 || (rootNode.Kind == yaml.DocumentNode && len(rootNode.Content) == 0) {
		return ParsedFrontmatter{
			Data:            map[string]any{},
			Mode:            mode,
			PlaceholderKeys: map[string]bool{},
		}
	}

	contentNode := &rootNode
	if rootNode.Kind == yaml.DocumentNode {
		contentNode = rootNode.Content[0]
	}

	if errReason := inspectYAMLNode(contentNode, 1, true); errReason != "" {
		return parseError(mode, errReason)
	}

	if contentNode.Kind == yaml.ScalarNode && contentNode.Tag == "!!null" {
		return ParsedFrontmatter{
			Data:            map[string]any{},
			Mode:            mode,
			PlaceholderKeys: map[string]bool{},
		}
	}
	if contentNode.Kind != yaml.MappingNode {
		return parseError(mode, fmt.Sprintf("frontmatter is not a mapping (got %s)", contentNode.ShortTag()))
	}

	decoded, errReason := decodeMappingNode(contentNode, 1)
	if errReason != "" {
		return parseError(mode, errReason)
	}

	restored := restorePlaceholders(decoded, tokens, sentinelPattern).(map[string]any)
	phKeys := computePlaceholderKeys(restored)
	return ParsedFrontmatter{
		Data:            restored,
		Mode:            mode,
		PlaceholderKeys: phKeys,
	}
}

func inspectYAMLNode(node *yaml.Node, depth int, isRoot bool) string {
	if depth > maxYAMLDepth {
		return "frontmatter is nested too deeply"
	}
	if node.Kind == yaml.AliasNode {
		name := node.Value
		return fmt.Sprintf("YAML anchors/aliases are not allowed: alias '*%s' at line %d", name, node.Line)
	}
	if node.Anchor != "" {
		return fmt.Sprintf("YAML anchors/aliases are not allowed: anchor '&%s' at line %d", node.Anchor, node.Line)
	}
	switch node.Kind {
	case yaml.MappingNode:
		seen := make(map[string]bool)
		var nonStringKeys []string
		for i := 0; i+1 < len(node.Content); i += 2 {
			kNode := node.Content[i]
			vNode := node.Content[i+1]
			if kNode.Kind == yaml.AliasNode {
				return fmt.Sprintf("YAML anchors/aliases are not allowed: alias '*%s' at line %d", kNode.Value, kNode.Line)
			}
			if kNode.Anchor != "" {
				return fmt.Sprintf("YAML anchors/aliases are not allowed: anchor '&%s' at line %d", kNode.Anchor, kNode.Line)
			}
			if kNode.Tag == "!!merge" || (kNode.Kind == yaml.ScalarNode && kNode.Value == "<<" && kNode.Style == 0) {
				return fmt.Sprintf("YAML merge keys are not allowed: merge key '<<' at line %d", kNode.Line)
			}
			if kNode.Kind != yaml.ScalarNode {
				return fmt.Sprintf("invalid YAML: unhashable key at line %d", kNode.Line)
			}
			keyID := kNode.Tag + ":" + kNode.Value
			if seen[keyID] {
				return fmt.Sprintf("duplicate key: duplicate key %q at line %d", kNode.Value, kNode.Line)
			}
			seen[keyID] = true
			if isRoot && kNode.Tag != "!!str" {
				nonStringKeys = append(nonStringKeys, kNode.Value)
			}
			if r := inspectYAMLNode(vNode, depth+1, false); r != "" {
				return r
			}
		}
		if len(nonStringKeys) > 0 {
			return fmt.Sprintf("non-string top-level key(s): %v", nonStringKeys)
		}
	case yaml.SequenceNode:
		for _, child := range node.Content {
			if r := inspectYAMLNode(child, depth+1, false); r != "" {
				return r
			}
		}
	}
	return ""
}

func decodeMappingNode(node *yaml.Node, depth int) (map[string]any, string) {
	if depth > maxYAMLDepth {
		return nil, "frontmatter is nested too deeply"
	}
	out := make(map[string]any, len(node.Content)/2)
	for i := 0; i+1 < len(node.Content); i += 2 {
		kNode := node.Content[i]
		vNode := node.Content[i+1]
		val, errReason := decodeAnyNode(vNode, depth+1)
		if errReason != "" {
			return nil, errReason
		}
		out[kNode.Value] = val
	}
	return out, ""
}

func decodeAnyNode(node *yaml.Node, depth int) (any, string) {
	if depth > maxYAMLDepth {
		return nil, "frontmatter is nested too deeply"
	}
	switch node.Kind {
	case yaml.MappingNode:
		return decodeMappingNode(node, depth)
	case yaml.SequenceNode:
		arr := make([]any, 0, len(node.Content))
		for _, item := range node.Content {
			v, errReason := decodeAnyNode(item, depth+1)
			if errReason != "" {
				return nil, errReason
			}
			arr = append(arr, v)
		}
		return arr, ""
	case yaml.ScalarNode:
		var val any
		if err := node.Decode(&val); err != nil {
			return nil, "invalid YAML: " + err.Error()
		}
		return val, ""
	default:
		return nil, ""
	}
}

func restorePlaceholders(value any, tokens []string, pattern *regexp.Regexp) any {
	switch v := value.(type) {
	case string:
		return pattern.ReplaceAllStringFunc(v, func(m string) string {
			sub := pattern.FindStringSubmatch(m)
			if len(sub) < 2 {
				return m
			}
			idx, err := strconv.Atoi(sub[1])
			if err != nil || idx < 0 || idx >= len(tokens) {
				return m
			}
			return tokens[idx]
		})
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, item := range v {
			rk := restorePlaceholders(k, tokens, pattern).(string)
			out[rk] = restorePlaceholders(item, tokens, pattern)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = restorePlaceholders(item, tokens, pattern)
		}
		return out
	default:
		return value
	}
}

func containsPlaceholder(value any) bool {
	switch v := value.(type) {
	case string:
		return placeholderAny.MatchString(v)
	case map[string]any:
		for k, item := range v {
			if containsPlaceholder(k) || containsPlaceholder(item) {
				return true
			}
		}
		return false
	case []any:
		for _, item := range v {
			if containsPlaceholder(item) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func computePlaceholderKeys(data map[string]any) map[string]bool {
	out := make(map[string]bool)
	for k, v := range data {
		if containsPlaceholder(k) || containsPlaceholder(v) {
			out[k] = true
		}
	}
	return out
}

// ReadFrontmatter reads path as bytes and parses its frontmatter.
func ReadFrontmatter(filePath, mode string) ParsedFrontmatter {
	if err := validateMode(mode); err != nil {
		return parseError(mode, err.Error())
	}
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return parseError(mode, fmt.Sprintf("unreadable file: %v", err))
	}
	return ParseFrontmatter(raw, mode)
}

// FromMapping constructs a ParsedFrontmatter from an already-parsed mapping.
func FromMapping(data map[string]any, mode string) ParsedFrontmatter {
	cp := make(map[string]any, len(data))
	for k, v := range data {
		cp[k] = v
	}
	return ParsedFrontmatter{
		Data:            cp,
		Mode:            mode,
		PlaceholderKeys: computePlaceholderKeys(cp),
	}
}

func check(parsed ParsedFrontmatter, keySets KeySets, mode string, extraValidators map[string]Validator) []Finding {
	if parsed.Error != nil {
		return []Finding{*parsed.Error}
	}
	data := parsed.Data
	if data == nil {
		data = map[string]any{}
	}
	known := make(map[string]bool, len(keySets.Required)+len(keySets.Optional))
	for k := range keySets.Required {
		known[k] = true
	}
	for k := range keySets.Optional {
		known[k] = true
	}

	var findings []Finding
	for key, value := range data {
		if key == BareModelKey {
			findings = append(findings, makeFinding(FMBareModel, key, "bare 'model' key; use tier-routed keys (P-013.4/P-013.5)"))
			continue
		}
		if keySets.Forbidden[key] {
			findings = append(findings, makeFinding(FMForbiddenKey, key, fmt.Sprintf("key '%s' is forbidden for this artifact", key)))
			continue
		}
		if !known[key] {
			findings = append(findings, makeFinding(FMUnknownKey, key, fmt.Sprintf("unknown key '%s'", key)))
		}
		if parsed.PlaceholderKeys[key] {
			if mode == ModeInstalled {
				findings = append(findings, makeFinding(FMUnresolvedPlaceholder, key, fmt.Sprintf("unresolved '{{...}}' placeholder in '%s'", key)))
			}
			continue
		}
		if !known[key] {
			continue
		}
		var validator Validator
		if extraValidators != nil {
			validator = extraValidators[key]
		}
		if validator == nil {
			validator = Validators[key]
		}
		if validator != nil {
			if problem := validator(value); problem != "" {
				findings = append(findings, makeFinding(FMTypeInvalid, key, fmt.Sprintf("invalid '%s': %s", key, problem)))
			}
		}
	}

	for key := range keySets.Required {
		if _, exists := data[key]; !exists {
			findings = append(findings, makeFinding(FMMissingRequired, key, fmt.Sprintf("missing required key '%s'", key)))
		}
	}

	return sortFindings(findings)
}

// CheckAgent checks agent frontmatter against profile and returns sorted findings.
func CheckAgent(parsed ParsedFrontmatter, profile, mode string) ([]Finding, error) {
	if err := validateMode(mode); err != nil {
		return nil, err
	}
	ks, err := AgentKeySets(profile)
	if err != nil {
		return nil, err
	}
	return check(parsed, ks, mode, nil), nil
}

// CheckSkill checks skill frontmatter; name must equal directoryName.
func CheckSkill(parsed ParsedFrontmatter, directoryName, mode string) ([]Finding, error) {
	if err := validateMode(mode); err != nil {
		return nil, err
	}
	skillNameValidator := func(value any) string {
		if problem := validateNonEmptyString(value); problem != "" {
			return problem
		}
		s := value.(string)
		if len(s) > SkillNameMaxLength {
			return fmt.Sprintf("longer than %d characters", SkillNameMaxLength)
		}
		if !SkillNamePattern.MatchString(s) {
			return fmt.Sprintf("%q does not match %s", s, SkillNamePattern.String())
		}
		if s != directoryName {
			return fmt.Sprintf("%q does not equal the skill directory name %q", s, directoryName)
		}
		return ""
	}
	return check(parsed, SkillKeySets(), mode, map[string]Validator{"name": skillNameValidator}), nil
}

// AgentProfileFor returns "tier-routed" for all agent definitions.
func AgentProfileFor(_ string) string {
	return ProfileTierRouted
}
