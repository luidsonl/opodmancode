package environment

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"opodmancode/internal/config"
	"opodmancode/internal/volumes"
)

var (
	// ErrNoCandidate means no environment covers the requested directory.
	ErrNoCandidate = errors.New("no environment covers directory")
	// ErrStalePointer means a stored default no longer names a usable env.
	ErrStalePointer = errors.New("stale directory environment pointer")
	// ErrProviderBlocked means an environment belongs to the inactive provider.
	ErrProviderBlocked = errors.New("environment provider is blocked by the active provider")
)

// AmbiguousError lists envs that cover a directory when no default exists.
type AmbiguousError struct {
	Directory string
	Names     []string
}

func (e *AmbiguousError) Error() string {
	return fmt.Sprintf("multiple environments cover %s: %s; run `opodmancode env use NAME %s`", e.Directory, strings.Join(e.Names, ", "), e.Directory)
}

// Selection is the resolved environment for a target directory.
type Selection struct {
	Config  *Config
	WorkDir string
	Source  string
}

// Resolver applies ADR-0008's precedence rules without touching sandboxes.
type Resolver struct {
	Store          Store
	ActiveProvider string
}

func (r Resolver) activeProvider() string {
	if r.ActiveProvider == "" {
		return "podman"
	}
	return r.ActiveProvider
}

func (r Resolver) checkProvider(cfg *Config) error {
	active := r.activeProvider()
	if cfg.Sandbox.Provider != active {
		return fmt.Errorf("%w: environment %q uses provider %q, but %q is the active provider; run `opodmancode config provider %s` to switch", ErrProviderBlocked, cfg.Name, cfg.Sandbox.Provider, active, cfg.Sandbox.Provider)
	}
	return nil
}

// Resolve selects an environment for target. override wins for one command and
// never mutates config. An exact saved pointer wins next; otherwise the deepest
// covering directory is used. Only environments matching ActiveProvider are selectable.
func (r Resolver) Resolve(override, target string, global *config.Config) (Selection, error) {
	if err := volumes.ValidateStoredDirectory(target); err != nil {
		return Selection{}, err
	}
	if override != "" {
		return r.selectNamed(override, target, "override")
	}
	if global == nil {
		return Selection{}, errors.New("global config is required for directory selection")
	}

	if name, err := global.DirectoryEnvironment(target); err == nil {
		return r.selectNamed(name, target, "saved default for this directory")
	} else if !errors.Is(err, config.ErrNoDirectoryEnvironment) {
		return Selection{}, err
	}

	configs, err := r.Store.List()
	if err != nil {
		return Selection{}, err
	}
	active := r.activeProvider()
	candidates := make([]*Config, 0, len(configs))
	for _, cfg := range configs {
		if cfg.Sandbox.Provider == active && cfg.Covers(target) {
			candidates = append(candidates, cfg)
		}
	}
	if len(candidates) == 0 {
		return Selection{}, fmt.Errorf("%w: %s", ErrNoCandidate, target)
	}
	sort.Slice(candidates, func(i, j int) bool {
		if depth(candidates[i].Directory) != depth(candidates[j].Directory) {
			return depth(candidates[i].Directory) > depth(candidates[j].Directory)
		}
		return candidates[i].Name < candidates[j].Name
	})

	bestDepth := depth(candidates[0].Directory)
	best := make([]*Config, 0, len(candidates))
	for _, cfg := range candidates {
		if depth(cfg.Directory) == bestDepth {
			best = append(best, cfg)
		}
	}
	if len(best) == 1 {
		source := "inherited from parent " + best[0].Directory
		if best[0].Directory == target {
			source = "only environment for this directory"
		}
		return r.selection(best[0], target, source)
	}

	root := best[0].Directory
	if name, err := global.DirectoryEnvironment(root); err == nil {
		for _, cfg := range best {
			if cfg.Name == name {
				return r.selection(cfg, target, "saved default for "+root)
			}
		}
		return Selection{}, fmt.Errorf("%w: %s points to %q, which is not an environment for that directory; run `opodmancode env use NAME %s`", ErrStalePointer, root, name, target)
	} else if !errors.Is(err, config.ErrNoDirectoryEnvironment) {
		return Selection{}, err
	}

	names := make([]string, 0, len(best))
	for _, cfg := range best {
		names = append(names, cfg.Name)
	}
	return Selection{}, &AmbiguousError{Directory: target, Names: names}
}

func (r Resolver) selectNamed(name, target, source string) (Selection, error) {
	cfg, err := r.Store.Load(name)
	if err != nil {
		if errors.Is(err, ErrNotFound) || errors.Is(err, ErrLegacy) {
			return Selection{}, fmt.Errorf("%w: %q is unavailable (%v); run `opodmancode env ls %s`", ErrStalePointer, name, err, target)
		}
		return Selection{}, err
	}
	if err := r.checkProvider(cfg); err != nil {
		return Selection{}, err
	}
	if !cfg.Covers(target) {
		return Selection{}, fmt.Errorf("%w: %q does not cover %s", ErrStalePointer, name, target)
	}
	return r.selection(cfg, target, source)
}

func (r Resolver) selection(cfg *Config, target, source string) (Selection, error) {
	workDir, err := cfg.WorkDir(target)
	if err != nil {
		return Selection{}, err
	}
	return Selection{Config: cfg, WorkDir: workDir, Source: source}, nil
}

// depth counts path components, not bytes, so selection follows directory
// hierarchy even when a shallower directory has a longer name.
func depth(dir string) int {
	cleaned := filepath.Clean(dir)
	if cleaned == string(filepath.Separator) {
		return 1
	}
	return strings.Count(cleaned, string(filepath.Separator))
}
