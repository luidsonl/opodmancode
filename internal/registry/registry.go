// Package registry resolves stable identifiers to adapter instances.
package registry

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

var (
	// ErrDuplicate means an identifier is already registered.
	ErrDuplicate = errors.New("duplicate registration")
	// ErrNotFound means an identifier is unsupported.
	ErrNotFound = errors.New("unsupported identifier")
)

// Registry maps identifiers to values of one type.
type Registry[T any] struct {
	entries map[string]T
}

// New creates an empty registry.
func New[T any]() *Registry[T] {
	return &Registry[T]{entries: make(map[string]T)}
}

// Register adds an identifier. Re-registering is rejected explicitly.
func (r *Registry[T]) Register(name string, value T) error {
	if err := validateName(name); err != nil {
		return err
	}
	if _, exists := r.entries[name]; exists {
		return fmt.Errorf("%w: %s", ErrDuplicate, name)
	}
	r.entries[name] = value
	return nil
}

// Resolve returns the value for an identifier or an explicit error.
func (r *Registry[T]) Resolve(name string) (T, error) {
	var zero T
	if err := validateName(name); err != nil {
		return zero, err
	}
	value, exists := r.entries[name]
	if !exists {
		return zero, fmt.Errorf("%w: %s", ErrNotFound, name)
	}
	return value, nil
}

// Names returns registered identifiers in stable order.
func (r *Registry[T]) Names() []string {
	names := make([]string, 0, len(r.entries))
	for name := range r.entries {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func validateName(name string) error {
	if name == "" || len(name) > 64 {
		return fmt.Errorf("invalid identifier %q", name)
	}
	if name == "." || name == ".." || strings.ContainsAny(name, `/\\`) {
		return fmt.Errorf("invalid identifier %q", name)
	}
	for _, r := range name {
		if r <= ' ' || r == 0x7f {
			return fmt.Errorf("invalid identifier %q", name)
		}
	}
	return nil
}
