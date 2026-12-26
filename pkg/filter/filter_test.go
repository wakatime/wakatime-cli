package filter_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/wakatime/wakatime-cli/pkg/filter"
	"github.com/wakatime/wakatime-cli/pkg/heartbeat"
	"github.com/wakatime/wakatime-cli/pkg/regex"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWithFiltering(t *testing.T) {
	tmpFile, err := os.CreateTemp(t.TempDir(), "")
	require.NoError(t, err)

	defer tmpFile.Close()

	first := testHeartbeat()
	first.Entity = tmpFile.Name()

	second := testHeartbeat()
	second.Time++

	opt := filter.WithFiltering(filter.Config{})
	h := opt(func(_ context.Context, hh []heartbeat.Heartbeat) ([]heartbeat.Result, error) {
		assert.Equal(t, []heartbeat.Heartbeat{
			{
				Branch:         heartbeat.PointerTo("heartbeat"),
				Category:       heartbeat.CodingCategory.String(),
				CursorPosition: heartbeat.PointerTo(12),
				Dependencies:   []string{"dep1", "dep2"},
				Entity:         tmpFile.Name(),
				EntityType:     heartbeat.FileType,
				IsWrite:        heartbeat.PointerTo(true),
				Language:       heartbeat.PointerTo("Go"),
				LineNumber:     heartbeat.PointerTo(42),
				Lines:          heartbeat.PointerTo(100),
				Project:        heartbeat.PointerTo("wakatime"),
				Time:           1585598060,
				UserAgent:      "wakatime/13.0.7",
			},
		}, hh)

		return []heartbeat.Result{
			{
				Status: 201,
			},
		}, nil
	})

	result, err := h(t.Context(), []heartbeat.Heartbeat{first, second})
	require.NoError(t, err)

	assert.Equal(t, []heartbeat.Result{
		{
			Status: 201,
		},
	}, result)
}

func TestWithLengthValidator(t *testing.T) {
	opt := filter.WithLengthValidator()
	h := opt(func(_ context.Context, _ []heartbeat.Heartbeat) ([]heartbeat.Result, error) {
		return []heartbeat.Result{}, errors.New("this should never be called")
	})

	result, err := h(t.Context(), []heartbeat.Heartbeat{})
	require.NoError(t, err)

	assert.Equal(t, result, []heartbeat.Result{})
}

func TestFilter(t *testing.T) {
	tmpFile, err := os.CreateTemp(t.TempDir(), "")
	require.NoError(t, err)

	defer tmpFile.Close()

	h := testHeartbeat()
	h.Entity = tmpFile.Name()

	err = filter.Filter(t.Context(), h, filter.Config{})
	require.NoError(t, err)
}

func TestFilter_NonFileTypeEmptyEntity(t *testing.T) {
	h := testHeartbeat()
	h.Entity = ""
	h.EntityType = heartbeat.AppType

	err := filter.Filter(t.Context(), h, filter.Config{})
	require.NoError(t, err)
}

func TestFilter_IsUnsavedEntity(t *testing.T) {
	h := testHeartbeat()
	h.Entity = "nonexisting"
	h.EntityType = heartbeat.FileType
	h.IsUnsavedEntity = true

	err := filter.Filter(t.Context(), h, filter.Config{})
	require.NoError(t, err)
}

func TestFilter_IncludeMatchOverwritesExcludeMatch(t *testing.T) {
	tmpFile, err := os.CreateTemp(t.TempDir(), "")
	require.NoError(t, err)

	defer tmpFile.Close()

	h := testHeartbeat()
	h.Entity = tmpFile.Name()

	err = filter.Filter(t.Context(), h, filter.Config{
		Exclude: []regex.Regex{
			regex.MustCompile(".*main.go$"),
		},
		Include: []regex.Regex{
			regex.MustCompile(".*/tmp/.*"),
		},
	})
	require.NoError(t, err)
}

func TestFilter_ErrMatchesExcludePattern(t *testing.T) {
	tmpFile, err := os.CreateTemp(t.TempDir(), "exclude-this-file")
	require.NoError(t, err)

	defer tmpFile.Close()

	h := testHeartbeat()
	h.Entity = tmpFile.Name()

	err = filter.Filter(t.Context(), h, filter.Config{
		Exclude: []regex.Regex{
			regex.MustCompile("^.*exclude-this-file.*$"),
		},
	})

	assert.EqualError(t, err, "filter by pattern: skipping because matches exclude pattern \"^.*exclude-this-file.*$\"")
}

func TestFilter_ErrNonExistingFile(t *testing.T) {
	h := testHeartbeat()

	err := filter.Filter(t.Context(), h, filter.Config{})

	assert.EqualError(t, err, "filter file: skipping because of non-existing file \"/tmp/main.go\"")
}

func TestFilter_ExistingProjectFile(t *testing.T) {
	tmpDir := t.TempDir()

	tmpFile, err := os.CreateTemp(tmpDir, "")
	require.NoError(t, err)

	defer tmpFile.Close()

	tmpFile2, err := os.Create(filepath.Join(tmpDir, ".wakatime-project"))
	require.NoError(t, err)

	defer tmpFile2.Close()

	h := testHeartbeat()
	h.Entity = tmpFile.Name()

	err = filter.Filter(t.Context(), h, filter.Config{
		IncludeOnlyWithProjectFile: true,
	})
	require.NoError(t, err)
}

func TestFilter_RemoteFileSkipsFiltering(t *testing.T) {
	h := testHeartbeat()
	h.LocalFile = h.Entity
	h.Entity = "ssh://wakatime:1234@192.168.1.1/path/to/remote/main.go"

	err := filter.Filter(t.Context(), h, filter.Config{})
	require.NoError(t, err)
}

func TestFilter_ErrNonExistingProjectFile(t *testing.T) {
	tmpFile, err := os.CreateTemp(t.TempDir(), "")
	require.NoError(t, err)

	defer tmpFile.Close()

	h := testHeartbeat()
	h.Entity = tmpFile.Name()

	err = filter.Filter(t.Context(), h, filter.Config{
		IncludeOnlyWithProjectFile: true,
	})

	assert.EqualError(t, err, "filter file: skipping because missing .wakatime-project file in parent path")
}

func TestFilter_NonFileEntity_ErrNonExistingProjectFile(t *testing.T) {
	h := testAIAppHeartbeat(t.TempDir())

	err := filter.Filter(t.Context(), h, filter.Config{
		IncludeOnlyWithProjectFile: true,
	})

	assert.EqualError(t, err, "filter project folder: skipping because missing .wakatime-project file in parent path")
}

func TestFilter_NonFileEntity_ExistingProjectFile(t *testing.T) {
	projectFolder := t.TempDir()

	f, err := os.Create(filepath.Join(projectFolder, ".wakatime-project"))
	require.NoError(t, err)
	require.NoError(t, f.Close())

	subFolder := filepath.Join(projectFolder, "sub", "folder")
	require.NoError(t, os.MkdirAll(subFolder, 0o755))

	h := testAIAppHeartbeat(subFolder)

	err = filter.Filter(t.Context(), h, filter.Config{
		IncludeOnlyWithProjectFile: true,
	})
	require.NoError(t, err)
}

func TestFilter_NonFileEntity_RelativeProjectFolder(t *testing.T) {
	tests := map[string]string{
		"current directory": ".",
		"subdirectory":      "sub",
	}

	for name, projectFolder := range tests {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()

			require.NoError(t, os.WriteFile(filepath.Join(dir, ".wakatime-project"), []byte{}, 0o644))
			require.NoError(t, os.MkdirAll(filepath.Join(dir, "sub"), 0o755))

			t.Chdir(dir)

			err := filter.Filter(t.Context(), testAIAppHeartbeat(projectFolder), filter.Config{
				IncludeOnlyWithProjectFile: true,
			})
			require.NoError(t, err)
		})
	}
}

func TestFilter_NonFileEntity_RelativeProjectFolder_ErrNonExistingProjectFile(t *testing.T) {
	t.Chdir(t.TempDir())

	err := filter.Filter(t.Context(), testAIAppHeartbeat("."), filter.Config{
		IncludeOnlyWithProjectFile: true,
	})

	assert.EqualError(t, err, "filter project folder: skipping because missing .wakatime-project file in parent path")
}

func TestFilter_NonFileEntity_ErrUnresolvableProjectFolder(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("removing the current working directory is only supported on linux")
	}

	dir := t.TempDir()
	t.Chdir(dir)

	// Removing the working directory makes resolving a relative path fail.
	require.NoError(t, os.Remove(dir))

	err := filter.Filter(t.Context(), testAIAppHeartbeat("."), filter.Config{
		IncludeOnlyWithProjectFile: true,
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), `filter project folder: skipping because failed to resolve project folder "."`)
}

func TestFilter_NonFileEntity_IncludeOnlyWithProjectFileDisabled(t *testing.T) {
	h := testAIAppHeartbeat(t.TempDir())

	err := filter.Filter(t.Context(), h, filter.Config{})
	require.NoError(t, err)
}

func TestFilter_NonFileEntity_WithoutProjectFolder(t *testing.T) {
	h := testAIAppHeartbeat("")

	err := filter.Filter(t.Context(), h, filter.Config{
		IncludeOnlyWithProjectFile: true,
	})
	require.NoError(t, err)
}

func TestWithFiltering_SkipsNonFileEntityWithoutProjectFile(t *testing.T) {
	projectFolder := t.TempDir()

	f, err := os.Create(filepath.Join(projectFolder, ".wakatime-project"))
	require.NoError(t, err)
	require.NoError(t, f.Close())

	tracked := testAIAppHeartbeat(projectFolder)
	untracked := testAIAppHeartbeat(t.TempDir())
	untracked.Time++

	opt := filter.WithFiltering(filter.Config{
		IncludeOnlyWithProjectFile: true,
	})
	h := opt(func(_ context.Context, hh []heartbeat.Heartbeat) ([]heartbeat.Result, error) {
		assert.Equal(t, []heartbeat.Heartbeat{tracked}, hh)

		return []heartbeat.Result{
			{
				Status: 201,
			},
		}, nil
	})

	result, err := h(t.Context(), []heartbeat.Heartbeat{tracked, untracked})
	require.NoError(t, err)

	assert.Equal(t, []heartbeat.Result{
		{
			Status: 201,
		},
	}, result)
}

func testAIAppHeartbeat(projectFolder string) heartbeat.Heartbeat {
	return heartbeat.Heartbeat{
		Category:            heartbeat.AICodingCategory.String(),
		Entity:              "Claude Code",
		EntityType:          heartbeat.AppType,
		ProjectPathOverride: projectFolder,
		Time:                1585598060,
		UserAgent:           "wakatime/13.0.7",
	}
}

func testHeartbeat() heartbeat.Heartbeat {
	return heartbeat.Heartbeat{
		Branch:          heartbeat.PointerTo("heartbeat"),
		Category:        heartbeat.CodingCategory.String(),
		CursorPosition:  heartbeat.PointerTo(12),
		Dependencies:    []string{"dep1", "dep2"},
		Entity:          "/tmp/main.go",
		EntityType:      heartbeat.FileType,
		IsWrite:         heartbeat.PointerTo(true),
		Language:        heartbeat.PointerTo("Go"),
		LineNumber:      heartbeat.PointerTo(42),
		Lines:           heartbeat.PointerTo(100),
		Project:         heartbeat.PointerTo("wakatime"),
		Time:            1585598060,
		UserAgent:       "wakatime/13.0.7",
		IsUnsavedEntity: false,
	}
}
