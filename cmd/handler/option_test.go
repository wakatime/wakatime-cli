package handler_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/wakatime/wakatime-cli/cmd/handler"
	"github.com/wakatime/wakatime-cli/pkg/heartbeat"
	"github.com/wakatime/wakatime-cli/pkg/params"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWithFormatting(t *testing.T) {
	opt := handler.WithFormatting()

	chain := heartbeat.NewHandle(noopMock{})
	hdl := opt(params.Params{})(chain)

	res, err := hdl(context.Background(), nil)
	require.NoError(t, err)

	assert.Len(t, res, 0)
}

func TestWithCategoryDetection(t *testing.T) {
	opt := handler.WithCategoryDetection()

	chain := heartbeat.NewHandle(noopMock{})
	hdl := opt(params.Params{})(chain)

	res, err := hdl(context.Background(), nil)
	require.NoError(t, err)

	assert.Len(t, res, 0)
}

func TestWithEntityModifier(t *testing.T) {
	opt := handler.WithEntityModifier()

	chain := heartbeat.NewHandle(noopMock{})
	hdl := opt(params.Params{})(chain)

	res, err := hdl(context.Background(), nil)
	require.NoError(t, err)

	assert.Len(t, res, 0)
}

func TestWithHeartbeatFiltering(t *testing.T) {
	opt := handler.WithHeartbeatFiltering()

	chain := heartbeat.NewHandle(noopMock{})
	hdl := opt(params.Params{})(chain)

	res, err := hdl(context.Background(), nil)
	require.NoError(t, err)

	assert.Len(t, res, 0)
}

func TestWithRemoteDetection(t *testing.T) {
	opt := handler.WithRemoteDetection()

	chain := heartbeat.NewHandle(noopMock{})
	hdl := opt(params.Params{})(chain)

	res, err := hdl(context.Background(), nil)
	require.NoError(t, err)

	assert.Len(t, res, 0)
}

func TestWithAPIKeyReplacing(t *testing.T) {
	opt := handler.WithAPIKeyReplacing()

	chain := heartbeat.NewHandle(noopMock{})
	hdl := opt(params.Params{})(chain)

	res, err := hdl(context.Background(), nil)
	require.NoError(t, err)

	assert.Len(t, res, 0)
}

func TestWithFileStatsDetection(t *testing.T) {
	opt := handler.WithFileStatsDetection()

	chain := heartbeat.NewHandle(noopMock{})
	hdl := opt(params.Params{})(chain)

	res, err := hdl(context.Background(), nil)
	require.NoError(t, err)

	assert.Len(t, res, 0)
}

func TestWithLanguageDetection(t *testing.T) {
	opt := handler.WithLanguageDetection()

	chain := heartbeat.NewHandle(noopMock{})
	hdl := opt(params.Params{})(chain)

	res, err := hdl(context.Background(), nil)
	require.NoError(t, err)

	assert.Len(t, res, 0)
}

func TestWithDependencyDetection(t *testing.T) {
	opt := handler.WithDependencyDetection()

	chain := heartbeat.NewHandle(noopMock{})
	hdl := opt(params.Params{})(chain)

	res, err := hdl(context.Background(), nil)
	require.NoError(t, err)

	assert.Len(t, res, 0)
}

func TestWithDependencyDetection_DetectsFileOnce(t *testing.T) {
	entity := filepath.Join(t.TempDir(), "main.go")
	require.NoError(t, os.WriteFile(entity, []byte("package main\n\nimport \"os\"\n"), 0600))

	opt := handler.WithDependencyDetection()

	send := func(language string) []string {
		hdl := opt(params.Params{})(heartbeat.NewHandle(echoMock{}))

		res, err := hdl(t.Context(), []heartbeat.Heartbeat{{
			Entity:     entity,
			EntityType: heartbeat.FileType,
			Language:   heartbeat.PointerTo(language),
		}})
		require.NoError(t, err)
		require.Len(t, res, 1)

		return res[0].Heartbeat.Dependencies
	}

	assert.Equal(t, []string{"os"}, send("Go"))

	require.NoError(t, os.WriteFile(entity, []byte("package main\n\nimport \"fmt\"\n"), 0600))

	assert.Equal(t, []string{"os"}, send("Go"), "the file must not be read again")
	assert.Empty(t, send("Python"), "another language must not use the cached result")
}

func TestWithLanguageDetection_DetectsFileOnce(t *testing.T) {
	dir := t.TempDir()
	entity := filepath.Join(dir, "main.h")
	source := filepath.Join(dir, "main.cpp")

	require.NoError(t, os.WriteFile(entity, []byte("int add(int a, int b);\n"), 0600))
	require.NoError(t, os.WriteFile(source, nil, 0600))

	opt := handler.WithLanguageDetection()

	send := func(guessLanguage bool) *string {
		hdl := opt(params.Params{
			Heartbeat: params.Heartbeat{GuessLanguage: guessLanguage},
		})(heartbeat.NewHandle(echoMock{}))

		res, err := hdl(t.Context(), []heartbeat.Heartbeat{{Entity: entity, EntityType: heartbeat.FileType}})
		require.NoError(t, err)
		require.Len(t, res, 1)

		return res[0].Heartbeat.Language
	}

	assert.Equal(t, heartbeat.PointerTo("C++"), send(false))

	// without the source file the header is no longer detected as C++
	require.NoError(t, os.Remove(source))

	assert.Equal(t, heartbeat.PointerTo("C++"), send(false), "the file must not be detected again")
	assert.NotEqual(t, heartbeat.PointerTo("C++"), send(true), "another setting must not use the cached result")
}

func TestWithProjectDetection(t *testing.T) {
	opt := handler.WithProjectDetection()

	chain := heartbeat.NewHandle(noopMock{})
	hdl := opt(params.Params{})(chain)

	res, err := hdl(context.Background(), nil)
	require.NoError(t, err)

	assert.Len(t, res, 0)
}

func TestWithProjectFiltering(t *testing.T) {
	opt := handler.WithProjectFiltering()

	chain := heartbeat.NewHandle(noopMock{})
	hdl := opt(params.Params{})(chain)

	res, err := hdl(context.Background(), nil)
	require.NoError(t, err)

	assert.Len(t, res, 0)
}

func TestWithHeartbeatSanitization(t *testing.T) {
	opt := handler.WithHeartbeatSanitization()

	chain := heartbeat.NewHandle(noopMock{})
	hdl := opt(params.Params{})(chain)

	res, err := hdl(context.Background(), nil)
	require.NoError(t, err)

	assert.Len(t, res, 0)
}

func TestWithFileExpertsValidation(t *testing.T) {
	opt := handler.WithFileExpertsValidation()

	chain := heartbeat.NewHandle(noopMock{})
	hdl := opt(params.Params{})(chain)

	res, err := hdl(context.Background(), nil)
	require.NoError(t, err)

	assert.Len(t, res, 0)
}

func TestWithRemoteCleanup(t *testing.T) {
	opt := handler.WithRemoteCleanup()

	chain := heartbeat.NewHandle(noopMock{})
	hdl := opt(params.Params{})(chain)

	res, err := hdl(context.Background(), nil)
	require.NoError(t, err)

	assert.Len(t, res, 0)
}

type echoMock struct{}

func (echoMock) SendHeartbeats(_ context.Context, hh []heartbeat.Heartbeat) ([]heartbeat.Result, error) {
	results := make([]heartbeat.Result, len(hh))

	for i := range hh {
		results[i] = heartbeat.Result{Heartbeat: hh[i]}
	}

	return results, nil
}
