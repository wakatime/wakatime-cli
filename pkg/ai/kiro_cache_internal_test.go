package ai

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestKiroLegacyCache(t *testing.T) {
	root := t.TempDir()
	sessions := filepath.Join(root, "workspace-sessions", "project")
	require.NoError(t, os.MkdirAll(sessions, 0o700))

	state := &parserCheckpoint{Sessions: make(map[string]*sessionCheckpoint)}
	g := Kiro{checkpoint: state, FallbackUserAgent: "plugin/1"}
	check := func(count int) {
		t.Helper()

		got, err := g.parseLegacyRoot(root)
		require.NoError(t, err)
		require.Len(t, got, count)
	}
	file := filepath.Join(root, "execution")
	require.NoError(t, os.WriteFile(file, []byte(`{"chatSessionId":"s",
"executionId":"e","startTime":1777312055796}`), 0o600))
	check(0)

	session := filepath.Join(sessions, "s.json")
	require.NoError(t, os.WriteFile(session, []byte(`{"sessionId":"s",
"history":[
{"message":{"role":"user","content":"Hi"}},
{"executionId":"e","message":{"role":"assistant"}}]}`), 0o600))
	check(1)

	data, err := json.Marshal(state)
	require.NoError(t, err)

	g.checkpoint = &parserCheckpoint{Sessions: make(map[string]*sessionCheckpoint)}
	require.NoError(t, json.Unmarshal(data, g.checkpoint))
	check(0)

	before := g.checkpoint.clone()

	require.NoError(t, os.WriteFile(file, []byte(`{"chatSessionId":"s",
"executionId":"e","startTime":1777312055800,"new":true}`), 0o600))
	check(1)
	require.NotEqual(t, before.KiroRoots, g.checkpoint.KiroRoots)
	check(0)
	require.NoError(t, os.Remove(file))
	check(0)
	require.Equal(t, kiroRootDigest(root), g.checkpoint.KiroRoots[root])
}
