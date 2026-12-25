package ai

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAntigravityTranscriptPaths(t *testing.T) {
	home := t.TempDir()
	generatedDir := filepath.Join(home, ".gemini", "antigravity-cli", "brain", "session", ".system_generated")
	transcript := filepath.Join(generatedDir, "logs", "transcript.jsonl")

	for _, dir := range []string{
		filepath.Join(generatedDir, "logs", "chunks", "transcript"),
		filepath.Join(generatedDir, "steps", "1"),
	} {
		require.NoError(t, os.MkdirAll(dir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "transcript.jsonl"), nil, 0o600))
	}

	require.NoError(t, os.WriteFile(transcript, nil, 0o600))

	transcripts, err := Gemini{}.antigravityTranscriptPaths(home)
	require.NoError(t, err)
	require.Len(t, transcripts, 1)

	assert.Equal(t, transcript, transcripts[0].path)
	assert.Equal(t, "session", transcripts[0].sessionID)
}

func TestAntigravitySkipDir(t *testing.T) {
	session := filepath.Join("brain", "session")
	generatedDir := filepath.Join(session, ".system_generated")

	tests := map[string]struct {
		Path     string
		Expected bool
	}{
		"session":       {Path: session},
		"scratch":       {Path: filepath.Join(session, "scratch")},
		"project logs":  {Path: filepath.Join(session, "scratch", "logs", "nested")},
		"generated":     {Path: generatedDir},
		"logs":          {Path: filepath.Join(generatedDir, "logs")},
		"steps":         {Path: filepath.Join(generatedDir, "steps"), Expected: true},
		"chunks of log": {Path: filepath.Join(generatedDir, "logs", "chunks"), Expected: true},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, test.Expected, antigravitySkipDir(test.Path))
		})
	}
}
