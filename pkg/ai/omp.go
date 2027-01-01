package ai

import (
	"context"
	"path/filepath"
)

// OMP contains parameters for detecting heartbeats from OMP logs.
type OMP ParserConfig

// Parse parses OMP logs for AI heartbeats.
func (g OMP) Parse(ctx context.Context) (Heartbeats, error) {
	home, err := aiUserHome(ctx)
	if err != nil {
		return nil, err
	}

	root := filepath.Join(home, ".omp")

	// Named profiles (omp --profile <name>) keep sessions under profiles/<name>/agent/sessions.
	profileRoots, err := immediateChildPaths(filepath.Join(root, "profiles"), filepath.Join("agent", "sessions"))
	if err != nil {
		return nil, err
	}

	paths := genericJSONPaths(filepath.Join(root, "agent", "sessions"), ".jsonl")
	paths.roots = append(paths.roots, profileRoots...)

	return parseGenericProvider(ctx, g, ParserConfig(g), paths)
}

// Name returns the OMP parser name.
func (OMP) Name() string { return "OMP" }
