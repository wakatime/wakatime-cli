package ai

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wakatime/wakatime-cli/pkg/heartbeat"
)

func codeBuddyCheckpointRun(t *testing.T, state *parserCheckpoint) (Heartbeats, Heartbeats) {
	t.Helper()

	parser := CodeBuddyCode(ParserConfig{After: state.discoveryAfter(), checkpoint: state})
	raw, err := parser.Parse(t.Context())
	require.NoError(t, err)

	return raw, state.filter(raw)
}

func TestCodeBuddyCheckpointSkipsUnchangedTranscripts(t *testing.T) {
	_, projectDir, sessionsDir := codeBuddyCodeTestDirs(t)
	stamp := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	modified := stamp.Add(24 * time.Hour)
	pathA := filepath.Join(sessionsDir, "a.jsonl")
	pathB := filepath.Join(sessionsDir, "b.jsonl")
	prompt := map[string]any{
		"timestamp": stamp.UnixMilli(), "type": "message", "role": "user",
		"sessionId": "session-a", "cwd": projectDir, "content": "create a file",
	}
	other := map[string]any{
		"timestamp": stamp.UnixMilli(), "type": "message", "role": "user",
		"sessionId": "session-b", "cwd": projectDir, "content": "another session",
	}

	codeBuddyCodeWriteTranscript(t, pathA, codeBuddyCodeJSONLines(t, prompt), modified)
	codeBuddyCodeWriteTranscript(t, pathB, codeBuddyCodeJSONLines(t, other), modified)

	state := &parserCheckpoint{global: stamp.Add(-time.Hour), Sessions: make(map[string]*sessionCheckpoint)}
	_, first := codeBuddyCheckpointRun(t, state)
	require.Len(t, first, 2)
	require.Len(t, state.Sources, 2)

	raw, again := codeBuddyCheckpointRun(t, state)
	assert.Empty(t, raw, "unchanged transcripts should not be parsed again")
	assert.Empty(t, again)

	// A tool call and its later result are paired when the changed file is reread.
	call := codeBuddyCodeToolCallRecord(t, "write-1", stamp.Add(time.Minute), projectDir, "Write", map[string]any{
		"file_path": "new.go", "content": "one\ntwo",
	})
	call["sessionId"] = "session-a"
	result := codeBuddyCodeToolResult("write-1", stamp.Add(2*time.Minute), "completed", map[string]any{
		"content": "Successfully created and wrote to new file",
	})
	result["sessionId"] = "session-a"
	codeBuddyCodeWriteTranscript(t, pathA, codeBuddyCodeJSONLines(t, prompt, call, result), modified.Add(time.Second))

	raw, changed := codeBuddyCheckpointRun(t, state)
	for _, h := range raw {
		assert.Equal(t, "session-a", h.AISession, "the unchanged transcript should remain skipped")
	}

	require.Len(t, changed, 2)
	assert.Equal(t, heartbeat.FileType, changed[1].EntityType)
	assert.Equal(t, filepath.ToSlash(filepath.Join(projectDir, "new.go")), changed[1].Entity)
	assert.Equal(t, heartbeat.PointerTo(2), changed[1].AILineChanges)
}

func TestCodeBuddyCheckpointRetriesUnreadableTranscript(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("file permissions cannot make this transcript unreadable")
	}

	_, projectDir, sessionsDir := codeBuddyCodeTestDirs(t)
	stamp := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(sessionsDir, "session.jsonl")
	prompt := map[string]any{
		"timestamp": stamp.UnixMilli(), "type": "message", "role": "user",
		"sessionId": "session", "cwd": projectDir, "content": "hello",
	}
	codeBuddyCodeWriteTranscript(t, path, codeBuddyCodeJSONLines(t, prompt), stamp.Add(24*time.Hour))
	require.NoError(t, os.Chmod(path, 0))
	t.Cleanup(func() { _ = os.Chmod(path, 0o600) })

	state := &parserCheckpoint{global: stamp.Add(-time.Hour), Sessions: make(map[string]*sessionCheckpoint)}
	_, failed := codeBuddyCheckpointRun(t, state)
	assert.Empty(t, failed)
	assert.NotContains(t, state.Sources, path, "a failed read must be retried")

	require.NoError(t, os.Chmod(path, 0o600))
	_, retried := codeBuddyCheckpointRun(t, state)
	require.Len(t, retried, 1)
}

func TestCodeBuddyCheckpointPrunesUndiscoveredSources(t *testing.T) {
	state := &parserCheckpoint{Sources: map[string]checkpointSource{"kept": {Size: 1}, "gone": {Size: 2}}}

	CodeBuddyCode{checkpoint: state}.pruneSources([]codeBuddyCodeTranscript{{path: "kept"}, {path: "new"}})

	assert.Equal(t, map[string]checkpointSource{"kept": {Size: 1}}, state.Sources)
}

func codeBuddyCheckpointUsage(stamp time.Time, session string, input int) map[string]any {
	return map[string]any{
		"timestamp": stamp.UnixMilli(),
		"type":      "message",
		"role":      "assistant",
		"sessionId": session,
		"message":   map[string]any{"usage": map[string]any{"input_tokens": input}},
	}
}

func TestCodeBuddyCheckpointCanceled(t *testing.T) {
	_, _, sessionsDir := codeBuddyCodeTestDirs(t)
	stamp := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(sessionsDir, "session.jsonl")
	codeBuddyCodeWriteTranscript(t, path, codeBuddyCodeJSONLines(t,
		codeBuddyCheckpointUsage(stamp, "session", 10)), stamp.Add(24*time.Hour))

	state := &parserCheckpoint{global: stamp.Add(-time.Hour), Sessions: make(map[string]*sessionCheckpoint)}
	codeBuddyCheckpointRun(t, state)
	before := state.clone()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	parser := CodeBuddyCode(ParserConfig{After: state.discoveryAfter(), checkpoint: state})
	_, err := parser.Parse(ctx)
	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, before, state)
}

func TestCodeBuddyCheckpointPendingSubagentKeepsCutoff(t *testing.T) {
	_, projectDir, sessionsDir := codeBuddyCodeTestDirs(t)
	stamp := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	modified := stamp.Add(24 * time.Hour)
	dir := filepath.Join(sessionsDir, "parent", "subagents")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	path := filepath.Join(dir, "agent.jsonl")
	call := codeBuddyCodeToolCallRecord(t, "write-1", stamp, projectDir, "Write", map[string]any{
		"file_path": "subagent.go", "content": "one\ntwo",
	})
	codeBuddyCodeWriteTranscript(t, path, codeBuddyCodeJSONLines(t, call), modified)

	state := &parserCheckpoint{global: stamp.Add(-time.Hour), Sessions: make(map[string]*sessionCheckpoint)}
	_, first := codeBuddyCheckpointRun(t, state)
	assert.Empty(t, first)
	require.Contains(t, state.Sessions, "parent/agent")

	state.global = stamp.Add(3 * time.Hour)
	result := codeBuddyCodeToolResult("write-1", stamp.Add(time.Minute), "completed", map[string]any{
		"content": "Successfully created and wrote to new file",
	})
	codeBuddyCodeWriteTranscript(t, path, codeBuddyCodeJSONLines(t, call, result), modified.Add(time.Second))
	_, completed := codeBuddyCheckpointRun(t, state)
	require.Len(t, completed, 1)
	assert.Equal(t, "parent/agent", completed[0].AISession)
	assert.Equal(t, filepath.ToSlash(filepath.Join(projectDir, "subagent.go")), completed[0].Entity)
	assert.Equal(t, heartbeat.PointerTo(2), completed[0].AILineChanges)
}

func TestCodeBuddyRecoveryAtomicReplacementSameSizeAndMtime(t *testing.T) {
	_, _, dir := codeBuddyCodeTestDirs(t)
	when := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	modified := when.Add(24 * time.Hour)
	path := filepath.Join(dir, "session.jsonl")
	replacement := filepath.Join(t.TempDir(), "replacement.jsonl")
	first := codeBuddyCheckpointUsage(when, "shared", 10)
	first["id"] = "same-id"
	second := codeBuddyCheckpointUsage(when.Add(time.Second), "shared", 20)
	second["id"] = "same-id"

	codeBuddyCodeWriteTranscript(t, path, codeBuddyCodeJSONLines(t, first), modified)

	state := &parserCheckpoint{global: when.Add(-time.Hour), Sessions: map[string]*sessionCheckpoint{}}
	_, initial := codeBuddyCheckpointRun(t, state)
	require.Len(t, initial, 1)

	oldInfo, err := os.Stat(path)
	require.NoError(t, err)
	codeBuddyCodeWriteTranscript(t, replacement, codeBuddyCodeJSONLines(t, second), modified)
	require.NoError(t, os.Rename(replacement, path))
	newInfo, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, oldInfo.Size(), newInfo.Size())
	require.True(t, oldInfo.ModTime().Equal(newInfo.ModTime()))
	require.False(t, os.SameFile(oldInfo, newInfo))

	_, result := codeBuddyCheckpointRun(t, state)
	if len(result) != 1 || result[0].AIInputTokens != 20 {
		t.Fatalf("new 20-token event missed after same-size/mtime atomic replacement: count=%d", len(result))
	}
}

func TestCodeBuddyCheckpointSharedBoundaryAfterRestart(t *testing.T) {
	_, _, dir := codeBuddyCodeTestDirs(t)
	stamp := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	state := &parserCheckpoint{global: stamp.Add(-time.Hour), Sessions: make(map[string]*sessionCheckpoint)}
	write := func(path string, minute int, counts ...int) {
		t.Helper()

		var rows []map[string]any
		for _, n := range counts {
			rows = append(rows, codeBuddyCheckpointUsage(stamp, "shared", n))
		}

		codeBuddyCodeWriteTranscript(t, filepath.Join(dir, path), codeBuddyCodeJSONLines(t, rows...),
			stamp.Add(time.Duration(minute)*time.Minute))
	}
	write("a.jsonl", 1, 10)
	write("b.jsonl", 1, 20)

	_, first := codeBuddyCheckpointRun(t, state)
	require.Len(t, first, 2)

	buf, err := json.Marshal(state)
	require.NoError(t, err)

	state = &parserCheckpoint{global: stamp}
	require.NoError(t, json.Unmarshal(buf, state))

	write("b.jsonl", 2, 23)

	_, second := codeBuddyCheckpointRun(t, state)
	require.Len(t, second, 1)
	assert.EqualValues(t, 3, second[0].AIInputTokens)

	write("a.jsonl", 3, 10, 17)

	_, third := codeBuddyCheckpointRun(t, state)
	require.Len(t, third, 1)
	assert.EqualValues(t, 17, third[0].AIInputTokens)

	write("b.jsonl", 4, 26)

	_, more := codeBuddyCheckpointRun(t, state)
	require.Len(t, more, 1)
	assert.EqualValues(t, 3, more[0].AIInputTokens)
}

func TestCodeBuddyCountsEachBilledStepOnce(t *testing.T) {
	stamp := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	step := func(kind string, seq int) any {
		return map[string]any{"timestamp": stamp.UnixMilli(), "type": kind, "providerData": map[string]any{
			"conversationRequestId": "request", "messageId": "response", "stepSeq": seq,
			"rawUsage": map[string]any{"prompt_tokens": 120, "prompt_cache_hit_tokens": 30, "completion_tokens": 10},
			"usage":    map[string]any{"inputTokens": 999, "outputTokens": 888},
		}}
	}
	values := []any{
		step("reasoning", 1), step("message", 1), step("function_call", 1), step("model-usage", 2),
		map[string]any{"timestamp": stamp.UnixMilli(), "type": "function_call", "name": "Write",
			"arguments": `{"input_tokens":1000,"file_path":"foo.go"}`},
		map[string]any{"timestamp": stamp.UnixMilli(), "type": "function_call_result",
			"output": `{"usage":{"output_tokens":500}}`},
		map[string]any{"timestamp": stamp.UnixMilli(), "role": "user", "type": "message",
			"content": `{"usage":{"input_tokens":222},"file_path":"fake.go"}`},
	}
	got := (CodeBuddyCode{}).parseTranscript(t.Context(), codeBuddyCodeTranscript{path: "s.jsonl"}, values)
	require.Len(t, got, 3)

	for _, h := range got[:2] {
		assert.EqualValues(t, 90, h.AIInputTokens)
		assert.EqualValues(t, 30, h.AICachedInputTokens)
		assert.EqualValues(t, 10, h.AIOutputTokens)
	}

	assert.Positive(t, got[2].AIPromptLength)
	assert.Zero(t, got[2].AIInputTokens)
	assert.Equal(t, heartbeat.AppType, got[2].EntityType)
}

func TestCodeBuddyCheckpointMigratesLegacyBoundary(t *testing.T) {
	_, _, sessionsDir := codeBuddyCodeTestDirs(t)
	stamp := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	modified := stamp.Add(24 * time.Hour)
	pathA := filepath.Join(sessionsDir, "a.jsonl")
	pathB := filepath.Join(sessionsDir, "b.jsonl")
	a := codeBuddyCheckpointUsage(stamp, "shared", 10)
	b := codeBuddyCheckpointUsage(stamp, "shared", 20)

	codeBuddyCodeWriteTranscript(t, pathA, codeBuddyCodeJSONLines(t, a), modified)
	codeBuddyCodeWriteTranscript(t, pathB, codeBuddyCodeJSONLines(t, b), modified)

	state := &parserCheckpoint{global: stamp.Add(-time.Hour), Sessions: make(map[string]*sessionCheckpoint)}
	legacy := CodeBuddyCode{After: state.discoveryAfter()}
	raw, err := legacy.Parse(t.Context())
	require.NoError(t, err)
	require.Len(t, state.filter(raw), 2)
	state.Sources = make(map[string]checkpointSource)

	for _, path := range []string{pathA, pathB} {
		info, err := os.Stat(path)
		require.NoError(t, err)

		state.Sources[path] = checkpointSource{Size: info.Size(), Modified: info.ModTime()}
	}

	_, migrated := codeBuddyCheckpointRun(t, state)
	assert.Empty(t, migrated, "creating source boundaries must not resend old events")

	codeBuddyCodeWriteTranscript(t, pathA, codeBuddyCodeJSONLines(t, a,
		codeBuddyCheckpointUsage(stamp, "shared", 15)), modified.Add(time.Second))
	_, added := codeBuddyCheckpointRun(t, state)
	require.Len(t, added, 1)
	assert.Equal(t, int64(15), added[0].AIInputTokens)
}

func TestCodeBuddyCheckpointRenamedTranscript(t *testing.T) {
	_, _, sessionsDir := codeBuddyCodeTestDirs(t)
	stamp := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	modified := stamp.Add(24 * time.Hour)
	oldPath := filepath.Join(sessionsDir, "old.jsonl")
	newPath := filepath.Join(sessionsDir, "renamed.jsonl")
	old := codeBuddyCheckpointUsage(stamp, "shared", 10)
	codeBuddyCodeWriteTranscript(t, oldPath, codeBuddyCodeJSONLines(t, old), modified)

	state := &parserCheckpoint{global: stamp.Add(-time.Hour), Sessions: make(map[string]*sessionCheckpoint)}
	_, first := codeBuddyCheckpointRun(t, state)
	require.Len(t, first, 1)
	require.NoError(t, os.Rename(oldPath, newPath))
	_, renamed := codeBuddyCheckpointRun(t, state)
	assert.Empty(t, renamed, "renaming a source must not replay its old boundary")

	codeBuddyCodeWriteTranscript(t, newPath, codeBuddyCodeJSONLines(t, old,
		codeBuddyCheckpointUsage(stamp, "shared", 15)), modified.Add(time.Second))
	_, added := codeBuddyCheckpointRun(t, state)
	require.Len(t, added, 1)
	assert.Equal(t, int64(15), added[0].AIInputTokens)
}

func TestCodeBuddyRecoveryRotationReusesOldPath(t *testing.T) {
	_, _, dir := codeBuddyCodeTestDirs(t)
	when := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	modified := when.Add(24 * time.Hour)
	original := filepath.Join(dir, "z.jsonl")
	rotated := filepath.Join(dir, "a.jsonl")
	old := codeBuddyCheckpointUsage(when, "shared", 10)
	old["id"] = "old-event"
	newer := codeBuddyCheckpointUsage(when, "shared", 5)
	newer["id"] = "new-event"

	codeBuddyCodeWriteTranscript(t, original, codeBuddyCodeJSONLines(t, old), modified)

	state := &parserCheckpoint{global: when.Add(-time.Hour), Sessions: map[string]*sessionCheckpoint{}}
	_, first := codeBuddyCheckpointRun(t, state)
	require.Len(t, first, 1)
	require.NoError(t, os.Rename(original, rotated))
	codeBuddyCodeWriteTranscript(t, original, codeBuddyCodeJSONLines(t, newer), modified.Add(time.Second))
	_, result := codeBuddyCheckpointRun(t, state)

	var tokens int64
	for _, h := range result {
		tokens += h.AIInputTokens
	}

	if tokens != 5 {
		t.Fatalf("rotation should emit only the 5-token new event, emitted total=%d count=%d", tokens, len(result))
	}
}

func TestCodeBuddyRecoveryAtomicTokenGrowthWithoutID(t *testing.T) {
	_, _, dir := codeBuddyCodeTestDirs(t)
	when := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	modified := when.Add(24 * time.Hour)
	path := filepath.Join(dir, "session.jsonl")
	replacement := filepath.Join(t.TempDir(), "replacement.jsonl")
	old := codeBuddyCheckpointUsage(when, "shared", 10)
	next := codeBuddyCheckpointUsage(when, "shared", 20)

	codeBuddyCodeWriteTranscript(t, path, codeBuddyCodeJSONLines(t, old), modified)

	state := &parserCheckpoint{global: when.Add(-time.Hour), Sessions: map[string]*sessionCheckpoint{}}
	_, initial := codeBuddyCheckpointRun(t, state)
	require.Len(t, initial, 1)
	codeBuddyCodeWriteTranscript(t, replacement, codeBuddyCodeJSONLines(t, next), modified)
	require.NoError(t, os.Rename(replacement, path))
	_, result := codeBuddyCheckpointRun(t, state)
	require.Len(t, result, 1)
	require.Equal(t, int64(10), result[0].AIInputTokens)
}
