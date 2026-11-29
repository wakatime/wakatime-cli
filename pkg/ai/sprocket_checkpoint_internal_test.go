package ai

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func sprocketCheckpointSync(t *testing.T, v *viper.Viper) Heartbeats {
	t.Helper()

	state, err := loadSyncCheckpoints(t.Context(), v, time.Time{})
	require.NoError(t, err)

	checkpoint := state.parser("Sprocket", time.Time{})
	got, err := (Sprocket{checkpoint: checkpoint}).Parse(t.Context())
	require.NoError(t, err)

	got = checkpoint.filter(got)

	require.NoError(t, state.save())

	return got
}

func TestSprocketCheckpointSkipsDecodingAndInvalidatesSidecar(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SPROCKET_DATA_DIR", root)
	thread := filepath.Join(root, "transcripts", "user", "thread")
	sprocketWriteRun(t, thread, "run", root, "0.5.3")
	path := filepath.Join(thread, "parts", "00000000.jsonl")
	modified := time.Unix(100, 0)

	sprocketWrite(t, path,
		`{"kind":"prompt","runId":"run","createdAt":1000,"prompt":{"text":"first"}}`+"\n")
	require.NoError(t, os.Chtimes(path, modified, modified))

	v := viper.New()
	v.Set("internal-config", filepath.Join(root, "internal.cfg"))
	require.Len(t, sprocketCheckpointSync(t, v), 1)

	sprocketWrite(t, path,
		`{"kind":"prompt","runId":"run","createdAt":2000,"prompt":{"text":"other"}}`+"\n")
	require.NoError(t, os.Chtimes(path, modified, modified))

	// A newer event hidden behind identical file metadata would be emitted if decoded.
	assert.Empty(t, sprocketCheckpointSync(t, v))

	sprocketWriteRun(t, thread, "run", root, "0.10.0")
	got := sprocketCheckpointSync(t, v)
	require.Len(t, got, 1)
	assert.Equal(t, 2.0, got[0].Time)
	assert.Contains(t, got[0].UserAgent, "Sprocket/0.10.0")
	assert.Empty(t, sprocketCheckpointSync(t, v))
}

func TestSprocketCheckpointNewChunkRestoresContext(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SPROCKET_DATA_DIR", root)
	thread := filepath.Join(root, "transcripts", "user", "thread")
	changed := filepath.Join(root, "changed")
	sprocketWriteRun(t, thread, "run", root, "0.5.3")
	sprocketWriteParts(t, filepath.Join(thread, "parts", "00000000.jsonl"), []sprocketPart{
		{Kind: "tool", RunID: "run", CreatedAt: 1000, Tool: &sprocketTool{
			ToolInvocationID: "cwd", Name: "set_cwd", Status: "completed",
			Output: sprocketJSON(t, map[string]any{"cwd": changed}),
		}},
		{Kind: "tool", RunID: "run", CreatedAt: 2000, Tool: &sprocketTool{
			ToolInvocationID: "read", Name: "parse_file", Status: "started",
			Input: sprocketJSON(t, map[string]any{"path": "main.go"}),
		}},
		{Kind: "tool", RunID: "run", CreatedAt: 3000, Tool: &sprocketTool{
			ToolInvocationID: "cwd-again", Name: "set_cwd", Status: "completed",
			Output: sprocketJSON(t, map[string]any{"cwd": root}),
		}},
	})

	v := viper.New()
	v.Set("internal-config", filepath.Join(root, "internal.cfg"))
	require.Len(t, sprocketCheckpointSync(t, v), 2)

	sprocketWriteParts(t, filepath.Join(thread, "parts", "00000200.jsonl"), []sprocketPart{
		{Kind: "tool", RunID: "run", CreatedAt: 5000, Tool: &sprocketTool{
			ToolInvocationID: "read", Status: "completed",
		}},
	})
	got := sprocketCheckpointSync(t, v)
	require.Len(t, got, 2)
	assert.Equal(t, filepath.ToSlash(filepath.Join(changed, "main.go")), got[1].Entity)
	assert.Equal(t, changed, got[1].ProjectPathOverride)
	assert.Equal(t, 5.0, got[1].Time)
	assert.Empty(t, sprocketCheckpointSync(t, v))
}
