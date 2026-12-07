package ops

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"sync"
)

// ErrUnknownOperation is returned when an operation is not registered.
var ErrUnknownOperation = errors.New("unknown operation")

var (
	identRe = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
	paramRe = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

	// reservedNamespaces are `gsd op` subcommand tokens; a namespace using one
	// would make `gsd op <namespace> <name>` dispatch ambiguous.
	reservedNamespaces = map[string]bool{"list": true, "allowlist": true, "run": true, "help": true}
	// reservedParams are CLI control flags that must not shadow a parameter.
	reservedParams = map[string]bool{"json": true, "help": true}
)

// OperationFunc is the handler signature every operation implements.
type OperationFunc func(ctx context.Context, params map[string]any) (OperationResult, error)

// OperationSpec declares one registered operation.
type OperationSpec struct {
	Namespace   string
	Name        string
	Description string
	Params      []ParamSpec
	// MCP projects the operation over `gsd mcp`; it defaults to false.
	MCP     bool
	Handler OperationFunc
}

// CanonicalName is the single-token name "<namespace>_<name>".
func (s OperationSpec) CanonicalName() string { return s.Namespace + "_" + s.Name }

func (s OperationSpec) clone() OperationSpec {
	s.Params = append([]ParamSpec(nil), s.Params...)
	return s
}

// Registry is a concurrency-safe operation registry.
type Registry struct {
	mu    sync.RWMutex
	byKey map[[2]string]OperationSpec
	byCan map[string]OperationSpec
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{byKey: map[[2]string]OperationSpec{}, byCan: map[string]OperationSpec{}}
}

var defaultRegistry = NewRegistry()

func init() {
	if err := ActivateDefaultRegistry(); err != nil {
		panic(fmt.Errorf("activate default operation registry: %w", err))
	}
}

// DefaultRegistry returns the process-wide production registry.
func DefaultRegistry() *Registry { return defaultRegistry }

// ActivateDefaultRegistry registers the operations owned by the ops package.
// Repeated calls are safe because each operation registration is idempotent.
func ActivateDefaultRegistry() error {
	if err := RegisterReviewOperations(defaultRegistry); err != nil {
		return err
	}
	return RegisterGitReadOperations(defaultRegistry)
}

func validateSpec(s OperationSpec) error {
	if !identRe.MatchString(s.Namespace) {
		return fmt.Errorf("invalid namespace %q: must match %s", s.Namespace, identRe)
	}
	if reservedNamespaces[s.Namespace] {
		return fmt.Errorf("namespace %q is a reserved gsd op subcommand", s.Namespace)
	}
	if !identRe.MatchString(s.Name) {
		return fmt.Errorf("invalid operation name %q: must match %s", s.Name, identRe)
	}
	if s.Handler == nil {
		return fmt.Errorf("operation %s has a nil handler", s.CanonicalName())
	}
	seen := map[string]bool{}
	for _, p := range s.Params {
		if !paramRe.MatchString(p.Name) {
			return fmt.Errorf("invalid parameter name %q: must be snake_case matching %s", p.Name, paramRe)
		}
		if reservedParams[p.Name] {
			return fmt.Errorf("parameter name %q is reserved", p.Name)
		}
		if seen[p.Name] {
			return fmt.Errorf("duplicate parameter %q", p.Name)
		}
		seen[p.Name] = true
		switch p.Type {
		case ParamString, ParamInt, ParamBool:
		default:
			return fmt.Errorf("parameter %q has unsupported type %q", p.Name, p.Type)
		}
	}
	return nil
}

// Register validates and adds spec, failing closed on any malformed or duplicate entry.
func (r *Registry) Register(spec OperationSpec) error {
	if err := validateSpec(spec); err != nil {
		return err
	}
	key := [2]string{spec.Namespace, spec.Name}
	can := spec.CanonicalName()
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.byKey[key]; dup {
		return fmt.Errorf("operation %s/%s already registered", spec.Namespace, spec.Name)
	}
	if prev, dup := r.byCan[can]; dup {
		return fmt.Errorf("canonical name %q of %s/%s collides with %s/%s", can, spec.Namespace, spec.Name, prev.Namespace, prev.Name)
	}
	stored := spec.clone()
	r.byKey[key] = stored
	r.byCan[can] = stored
	return nil
}

// Get returns the operation registered under (namespace, name).
func (r *Registry) Get(namespace, name string) (OperationSpec, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.byKey[[2]string{namespace, name}]
	if !ok {
		return OperationSpec{}, false
	}
	return s.clone(), true
}

// LookupCanonical returns the operation with the given canonical name.
func (r *Registry) LookupCanonical(canonical string) (OperationSpec, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.byCan[canonical]
	if !ok {
		return OperationSpec{}, false
	}
	return s.clone(), true
}

// List returns every operation sorted by canonical name.
func (r *Registry) List() []OperationSpec {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]OperationSpec, 0, len(r.byCan))
	for _, s := range r.byCan {
		out = append(out, s.clone())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CanonicalName() < out[j].CanonicalName() })
	return out
}

// ProjectionAllowlist returns the sorted canonical names of MCP-projected operations.
func (r *Registry) ProjectionAllowlist() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := []string{}
	for can, s := range r.byCan {
		if s.MCP {
			out = append(out, can)
		}
	}
	sort.Strings(out)
	return out
}

// Invoke validates params and runs the operation registered under (namespace, name).
func (r *Registry) Invoke(ctx context.Context, namespace, name string, params map[string]any) (OperationResult, error) {
	s, ok := r.Get(namespace, name)
	if !ok {
		return OperationResult{}, fmt.Errorf("%w: %s/%s", ErrUnknownOperation, namespace, name)
	}
	return invoke(ctx, s, params)
}

// InvokeCanonical is Invoke addressed by canonical name.
func (r *Registry) InvokeCanonical(ctx context.Context, canonical string, params map[string]any) (OperationResult, error) {
	s, ok := r.LookupCanonical(canonical)
	if !ok {
		return OperationResult{}, fmt.Errorf("%w: %s", ErrUnknownOperation, canonical)
	}
	return invoke(ctx, s, params)
}

func invoke(ctx context.Context, s OperationSpec, params map[string]any) (res OperationResult, err error) {
	valid, err := ValidateParams(s.Params, params)
	if err != nil {
		return OperationResult{}, err
	}
	// A panicking handler must not take down the caller (for example the
	// long-lived stdio MCP server); surface it as an ordinary handler failure.
	defer func() {
		if rec := recover(); rec != nil {
			res = OperationResult{}
			err = fmt.Errorf("operation %s failed: panic: %v", s.CanonicalName(), rec)
		}
	}()
	res, err = s.Handler(ctx, valid)
	if err != nil {
		// %v (not %w): a handler-returned error, even a *ParamError, must never
		// be mistaken for caller-side parameter validation failure.
		return OperationResult{}, fmt.Errorf("operation %s failed: %v", s.CanonicalName(), err)
	}
	if err := ValidateResult(res); err != nil {
		return OperationResult{}, fmt.Errorf("operation %s: %w", s.CanonicalName(), err)
	}
	return res, nil
}
