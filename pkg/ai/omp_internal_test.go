package ai

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func ompSession(prompt string) string {
	return fmt.Sprintf(`{"timestamp":"2026-09-20T10:00:00Z","type":"user","content":%q}
{"timestamp":"2026-09-20T10:00:01Z","type":"assistant","content":"done"}
`, prompt)
}

func ompParsePrompts(t *testing.T) (count, length int) {
	t.Helper()

	hh, err := (OMP{}).Parse(t.Context())
	require.NoError(t, err)

	return len(hh), updateTotals(hh).prompt
}

func TestOMPSessionLocations(t *testing.T) {
	t.Run("profile", func(t *testing.T) {
		home := updateTestHome(t)
		updateWrite(t, filepath.Join(home, ".omp", "profiles", "work", "agent", "sessions", "p", "a.jsonl"),
			ompSession("work"))

		count, length := ompParsePrompts(t)
		assert.Equal(t, 1, count)
		assert.Equal(t, 4, length)
	})

	t.Run("default, no profiles directory", func(t *testing.T) {
		home := updateTestHome(t)
		updateWrite(t, filepath.Join(home, ".omp", "agent", "sessions", "p", "a.jsonl"), ompSession("default"))

		count, length := ompParsePrompts(t)
		assert.Equal(t, 1, count)
		assert.Equal(t, 7, length)
	})

	t.Run("default and profiles", func(t *testing.T) {
		home := updateTestHome(t)
		updateWrite(t, filepath.Join(home, ".omp", "agent", "sessions", "p", "a.jsonl"), ompSession("default"))
		updateWrite(t, filepath.Join(home, ".omp", "profiles", "work", "agent", "sessions", "p", "b.jsonl"),
			ompSession("work"))
		updateWrite(t, filepath.Join(home, ".omp", "profiles", "home", "agent", "sessions", "p", "c.jsonl"),
			ompSession("home"))
		// Not a session store.
		updateWrite(t, filepath.Join(home, ".omp", "profiles", "work", "agent", "other", "d.jsonl"),
			ompSession("ignored"))

		count, length := ompParsePrompts(t)
		assert.Equal(t, 3, count)
		assert.Equal(t, 7+4+4, length)
	})

	t.Run("no omp directory", func(t *testing.T) {
		updateTestHome(t)

		count, _ := ompParsePrompts(t)
		assert.Zero(t, count)
	})
}
