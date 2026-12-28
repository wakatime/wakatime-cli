package ai_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/wakatime/wakatime-cli/pkg/ai"
	"github.com/wakatime/wakatime-cli/pkg/heartbeat"
)

func TestOMPWriteLineChanges(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	dir := filepath.Join(home, ".omp", "agent", "sessions", "project")
	require.NoError(t, os.MkdirAll(dir, 0o755))

	write := func(id, path, content string) map[string]any {
		return map[string]any{
			"type": "toolCall", "name": "write", "id": id,
			"arguments": map[string]any{"path": path, "content": content},
		}
	}
	result := func(id string, failed bool, details map[string]any) string {
		return mustJSONLine(t, map[string]any{
			"type": "message", "timestamp": "2026-04-19T12:00:03Z",
			"message": map[string]any{
				"role": "toolResult", "toolName": "write", "toolCallId": id, "isError": failed,
				"content": []any{map[string]any{"type": "text", "text": "write result"}},
				"details": details,
			},
		})
	}

	path := filepath.Join(home, "example.ts")
	transcript := []string{
		mustJSONLine(t, map[string]any{
			"type": "message", "timestamp": "2026-04-19T12:00:01Z",
			"message": map[string]any{"role": "assistant", "content": []any{
				write("w1", "example.ts", strings.Repeat("line\n", 11)),
				write("w2", "other.ts", "one\r\ntwo"),
				write("w3", "failed.ts", "not saved"),
				write("w4", "diff.ts", "one\ntwo\nthree"),
			}},
		}),
		result("w3", true, nil),
		result("w2", false, nil),
		result("w1", false, map[string]any{"resolvedPath": path}),
		result("w1", false, map[string]any{"resolvedPath": path}),
		result("w4", false, map[string]any{"diff": "+added"}),
	}

	require.NoError(t, os.WriteFile(filepath.Join(dir, "session.jsonl"), []byte(strings.Join(transcript, "\n")), 0o600))

	// A result can arrive on the next sync, after the call's timestamp.
	for _, after := range []time.Time{{}, time.Date(2026, 4, 19, 12, 0, 2, 0, time.UTC)} {
		got, err := (ai.OMP{After: after}).Parse(t.Context())
		require.NoError(t, err)

		var files ai.Heartbeats

		for _, h := range got {
			if h.EntityType == heartbeat.FileType {
				files = append(files, h)
			}
		}

		require.Len(t, files, 3)

		for i, want := range []struct {
			path  string
			lines int
		}{{"other.ts", 2}, {filepath.ToSlash(path), 11}, {"diff.ts", 1}} {
			require.Equal(t, want.path, files[i].Entity)
			require.NotNil(t, files[i].AILineChanges)
			require.Equal(t, want.lines, *files[i].AILineChanges)
		}
	}
}
