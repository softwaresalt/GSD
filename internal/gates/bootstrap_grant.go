package gates

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"gopkg.in/yaml.v3"
)

// Constants for bootstrap grant validation.
const (
	BootstrapGrantEnvVar     = "GSD_BOOTSTRAP_GRANT"
	BootstrapReasonField     = "closure_bootstrap_reason"
	MaxBootstrapReasonLength = 240
)

var (
	bootstrapTaskRe   = regexp.MustCompile(`^212(?:\.\d+)*-[FT]$`)
	bootstrapReasonRe = regexp.MustCompile(`^[\x20-\x7e]+$`)
)

// BootstrapRejection is a structured rejection when a bootstrap grant or reason is invalid.
type BootstrapRejection struct {
	Field  string
	Reason string
}

// GrantResolution holds the result of resolving a bootstrap grant from environment and task file.
type GrantResolution struct {
	Token     string
	Rejection *BootstrapRejection
}

func resolveEnvLookup(environ map[string]string, name string) (string, bool) {
	if environ != nil {
		v, ok := environ[name]
		return v, ok
	}
	return os.LookupEnv(name)
}

func rejectTaskLink(target string) *BootstrapRejection {
	info, err := os.Lstat(target)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return &BootstrapRejection{
			Field:  BootstrapGrantEnvVar,
			Reason: fmt.Sprintf("cannot inspect task file %q: %v", target, err),
		}
	}
	if backlogroot.IsSymlinkOrReparsePoint(target) {
		return &BootstrapRejection{
			Field:  BootstrapGrantEnvVar,
			Reason: fmt.Sprintf("task file %q is a symlink or reparse point", target),
		}
	}
	if !info.Mode().IsRegular() {
		return &BootstrapRejection{
			Field:  BootstrapGrantEnvVar,
			Reason: fmt.Sprintf("task file %q is not a regular file", target),
		}
	}
	return nil
}

func locateTaskParentID(workspace, taskID string, environ map[string]string) (string, bool, *BootstrapRejection) {
	root, err := backlogroot.Resolve(workspace, environ)
	if err != nil {
		return "", false, &BootstrapRejection{Field: BootstrapGrantEnvVar, Reason: err.Error()}
	}
	if root == "" {
		return "", false, nil
	}
	for _, sub := range []string{"queue", "archive"} {
		subDir := filepath.Join(root, sub)
		if _, err := os.Lstat(subDir); err == nil {
			if backlogroot.IsSymlinkOrReparsePoint(subDir) {
				return "", false, &BootstrapRejection{
					Field:  BootstrapGrantEnvVar,
					Reason: fmt.Sprintf("backlog %s directory %q is a symlink or reparse point", sub, subDir),
				}
			}
		}
		cand := filepath.Join(subDir, taskID+".md")
		if rej := rejectTaskLink(cand); rej != nil {
			return "", false, rej
		}
		if _, err := os.Stat(cand); err != nil {
			continue
		}
		raw, err := os.ReadFile(cand)
		if err != nil {
			return "", false, &BootstrapRejection{
				Field:  BootstrapGrantEnvVar,
				Reason: fmt.Sprintf("cannot read task file %q: %v", cand, err),
			}
		}
		m := frontmatterRegex.FindSubmatch(raw)
		if m == nil {
			return "", false, &BootstrapRejection{
				Field:  BootstrapGrantEnvVar,
				Reason: fmt.Sprintf("task file %q has no YAML frontmatter", cand),
			}
		}
		var parsed map[string]any
		if err := yaml.Unmarshal(m[1], &parsed); err != nil || parsed == nil {
			return "", false, &BootstrapRejection{
				Field:  BootstrapGrantEnvVar,
				Reason: fmt.Sprintf("task file %q has malformed frontmatter", cand),
			}
		}
		pid := parsed["parent_id"]
		if pid == nil {
			return "", true, nil
		}
		pidStr, ok := pid.(string)
		if !ok || strings.TrimSpace(pidStr) == "" {
			return "", false, &BootstrapRejection{
				Field:  BootstrapGrantEnvVar,
				Reason: fmt.Sprintf("task %q frontmatter `parent_id` must be a non-empty string", taskID),
			}
		}
		return strings.TrimSpace(pidStr), true, nil
	}
	return "", false, nil
}

// ResolveBootstrapGrant resolves the caller-supplied bootstrap grant token for taskID.
func ResolveBootstrapGrant(taskID string, workspace string, environ map[string]string) GrantResolution {
	raw, exists := resolveEnvLookup(environ, BootstrapGrantEnvVar)
	if !exists {
		return GrantResolution{}
	}
	token := strings.TrimSpace(raw)
	if token == "" {
		return GrantResolution{
			Rejection: &BootstrapRejection{
				Field:  BootstrapGrantEnvVar,
				Reason: fmt.Sprintf("%s is set to an empty or whitespace-only value", BootstrapGrantEnvVar),
			},
		}
	}
	if !bootstrapTaskRe.MatchString(taskID) {
		return GrantResolution{
			Rejection: &BootstrapRejection{
				Field:  BootstrapGrantEnvVar,
				Reason: fmt.Sprintf("task %q is outside the 212-F bootstrap hierarchy (`^212(?:\\.\\d+)*-[FT]$`)", taskID),
			},
		}
	}
	if token != taskID {
		return GrantResolution{
			Rejection: &BootstrapRejection{
				Field:  BootstrapGrantEnvVar,
				Reason: fmt.Sprintf("%s=%q does not match target task %q", BootstrapGrantEnvVar, token, taskID),
			},
		}
	}
	if workspace != "" {
		parentID, found, rej := locateTaskParentID(workspace, taskID, environ)
		if rej != nil {
			return GrantResolution{Rejection: rej}
		}
		if !found {
			return GrantResolution{
				Rejection: &BootstrapRejection{
					Field:  BootstrapGrantEnvVar,
					Reason: fmt.Sprintf("task %q file not found in backlog queue/ or archive/", taskID),
				},
			}
		}
		if taskID == "212-F" {
			if parentID != "" && !bootstrapTaskRe.MatchString(parentID) {
				return GrantResolution{
					Rejection: &BootstrapRejection{
						Field:  BootstrapGrantEnvVar,
						Reason: fmt.Sprintf("feature %q has unexpected parent_id %q", taskID, parentID),
					},
				}
			}
		} else if parentID == "" || !bootstrapTaskRe.MatchString(parentID) {
			return GrantResolution{
				Rejection: &BootstrapRejection{
					Field:  BootstrapGrantEnvVar,
					Reason: fmt.Sprintf("task %q has parent_id %v outside the 212-F hierarchy", taskID, parentID),
				},
			}
		}
	}
	return GrantResolution{Token: token}
}

// ValidateBootstrapReason validates custom_fields.closure_bootstrap_reason for taskID.
func ValidateBootstrapReason(taskID string, customFields map[string]any) *BootstrapRejection {
	if !bootstrapTaskRe.MatchString(taskID) {
		return &BootstrapRejection{
			Field:  BootstrapReasonField,
			Reason: fmt.Sprintf("task %q is outside the 212-F bootstrap hierarchy", taskID),
		}
	}
	raw, exists := customFields[BootstrapReasonField]
	if !exists || raw == nil {
		return &BootstrapRejection{
			Field:  BootstrapReasonField,
			Reason: fmt.Sprintf("missing required `custom_fields.%s`", BootstrapReasonField),
		}
	}
	s, ok := raw.(string)
	if !ok {
		return &BootstrapRejection{
			Field:  BootstrapReasonField,
			Reason: fmt.Sprintf("`custom_fields.%s` must be a string", BootstrapReasonField),
		}
	}
	reason := strings.TrimSpace(s)
	if reason == "" {
		return &BootstrapRejection{
			Field:  BootstrapReasonField,
			Reason: fmt.Sprintf("`custom_fields.%s` must not be empty", BootstrapReasonField),
		}
	}
	if len(reason) > MaxBootstrapReasonLength {
		return &BootstrapRejection{
			Field:  BootstrapReasonField,
			Reason: fmt.Sprintf("`custom_fields.%s` exceeds %d characters", BootstrapReasonField, MaxBootstrapReasonLength),
		}
	}
	if !bootstrapReasonRe.MatchString(reason) {
		return &BootstrapRejection{
			Field:  BootstrapReasonField,
			Reason: fmt.Sprintf("`custom_fields.%s` must be single-line printable ASCII", BootstrapReasonField),
		}
	}
	return nil
}
