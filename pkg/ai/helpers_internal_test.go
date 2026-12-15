package ai

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wakatime/wakatime-cli/pkg/heartbeat"
	"github.com/wakatime/wakatime-cli/pkg/ini"
	"github.com/wakatime/wakatime-cli/pkg/params"
)

type panicJSONUnmarshaler struct{}

func (*panicJSONUnmarshaler) UnmarshalJSON([]byte) error {
	panic("boom")
}

func TestAIModelUserAgentTokenFamilyAndVersion(t *testing.T) {
	tests := []struct {
		name       string
		model      string
		complexity string
		want       string
	}{
		{"series prefix", "atlas-a3.1-pro", "", "atlas/3.1-pro"},
		{"provider and series prefix", "vendor/atlas-a3.1-pro", "", "atlas/3.1-pro"},
		{"underscores", "atlas_a3.1_pro", "", "atlas/3.1-pro"},
		{"already formatted series", "atlas/3.1-pro", "", "atlas/3.1-pro"},
		{"letter version", "example-model-i", "", "example-model/i"},
		{"different letter version", "example-model-f", "", "example-model/f"},
		{"provider and letter version", "vendor/example-model-i", "", "example-model/i"},
		{"already formatted letter version", "example-model/i", "", "example-model/i"},
		{"formatted letter version with suffix", "example-model/i-high", "", "example-model/i-high"},
		{"letter version with complexity", "example-model-i", "high", "example-model/i-high"},
		{"existing complexity", "example-model-i-HIGH", "high", "example-model/i-HIGH"},
		{"provider with auto selection", "vendor/auto", "", ""},
		{"single unversioned token", "auto", "", ""},
		{"existing GPT format", "gpt-5.2", "high", "gpt/5.2-high"},
		{"existing Claude format", "claude-opus-4.1", "medium", "opus/4.1-medium"},
		{"existing provider model", "openai/o3-mini", "", "o/3-mini"},
		{"provider with hyphen", "openai-o3-mini", "", "o/3-mini"},
		{"provider with whitespace", "OpenAI o3-mini", "", "o/3-mini"},
		{"hunyuan series", "hunyuan-t1", "", "hunyuan/1"},
		{"word version with effort", "deepseek-chat", "high", "deepseek/chat-high"},
		{"short family with effort", "foo-i", "high", "foo/i-high"},
		{"existing version prefix", "atlas-v3", "", "atlas/3"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := aiModelUserAgentToken(tt.model, tt.complexity)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, got, aiModelUserAgentToken(got, ""))
		})
	}
}

func TestParserIDStringAndPlugins(t *testing.T) {
	assert.Equal(t, "Claude", aiPlugin(Claude{}, ""))
	assert.Equal(t, "Claude/1.2.3", aiPlugin(Claude{}, "1.2.3"))
	assert.Equal(t, "Codex", aiPlugin(Codex{}, ""))
	assert.Equal(t, "Codex/1.2.3", aiPlugin(Codex{}, "1.2.3"))
	assert.Equal(t, "DeepSeek Harness", aiPlugin(DeepSeek{}, ""))
	assert.Equal(t, "CodeBuddy Code", aiPlugin(CodeBuddyCode{}, ""))
	assert.Equal(t, "Grok Build", aiPlugin(GrokBuild{}, ""))
	assert.Equal(t, "Grok Build/1.2.3", aiPlugin(GrokBuild{}, "1.2.3"))
	assert.Equal(t, "opus/4.1-medium", aiModelUserAgentToken("claude-opus-4.1", "medium"))
	assert.Equal(t, "fable/5", aiModelUserAgentToken("claude-fable-5", ""))
	assert.Equal(t, "fable/5-high", aiModelUserAgentToken("claude-fable-5", "high"))
	assert.Equal(t, "mythos/5", aiModelUserAgentToken("claude-mythos-5", ""))
	assert.Equal(t, "gpt/5.2", aiModelUserAgentToken("gpt-5.2", ""))
	assert.Equal(t, "qwen/3-coder-plus", aiModelUserAgentToken("qwen3-coder-plus", ""))
	assert.Empty(t, aiModelUserAgentToken("", ""))
	assert.Equal(t, "Continue", aiPlugin(Continue{}, ""))
	assert.Equal(t, "Continue/gpt-5.2", aiPlugin(Continue{}, "gpt-5.2"))
	assert.Equal(t, "Cody", aiPlugin(Cody{}, ""))
	assert.Equal(t, "Cody/claude-3.5", aiPlugin(Cody{}, "claude-3.5"))
	assert.Equal(t, "Roo Code", aiPlugin(RooCode{}, ""))
	assert.Equal(t, "OpenCode", aiPlugin(OpenCode{}, ""))
	assert.Equal(t, "Copilot", aiPlugin(Copilot{}, Copilot{}.version(nil)))
	assert.Equal(t, "Copilot/0.42.3", aiPlugin(Copilot{}, Copilot{}.version(&copilotAgent{ExtensionVersion: "0.42.3"})))
	assert.Equal(t, "Cursor", aiPlugin(Cursor{}, ""))
	assert.Equal(t, "Windsurf", aiPlugin(Windsurf{}, ""))
	assert.Equal(t, "Qoder", aiPlugin(Qoder{}, ""))
	assert.Equal(t, "Kiro", aiPlugin(Kiro{}, ""))
	assert.Equal(t, "Cline", aiPlugin(Cline{}, ""))
	assert.Equal(t, "Gemini", aiPlugin(Gemini{}, ""))
	assert.Equal(t, "Qwen Code/1.2.3", aiPlugin(QwenCode{}, "1.2.3"))
	assert.Equal(t, "Pi", aiPlugin(Pi{}, ""))
	assert.Equal(t, "Goose", aiPlugin(Goose{}, ""))
}

func TestTimestampAtOrAfterCutoff(t *testing.T) {
	cutoff := time.Date(2026, 7, 15, 19, 6, 59, 531000000, time.UTC)

	assert.False(t, timestampAtOrAfterCutoff(cutoff.Add(-time.Nanosecond), cutoff))
	assert.True(t, timestampAtOrAfterCutoff(cutoff, cutoff))
	assert.True(t, timestampAtOrAfterCutoff(cutoff.Add(time.Nanosecond), cutoff))
}

func TestHeartbeatTimestampPreservesSubsecondPrecision(t *testing.T) {
	timestamp := time.Date(2026, 7, 15, 19, 6, 59, 531000000, time.UTC)

	assert.WithinDuration(t, timestamp, heartbeatTime(heartbeatTimestamp(timestamp)), time.Microsecond)
}

func TestEntityUserAgentsAndAIUserAgent(t *testing.T) {
	ctx := context.Background()

	userAgents := entityUserAgents([]heartbeat.Heartbeat{
		{Entity: "/tmp/main.go", UserAgent: "editor/1.0.0"},
		{Entity: "", UserAgent: "skip-empty-entity"},
		{Entity: "/tmp/skip.go", UserAgent: ""},
	})

	assert.Equal(t, map[string]string{"/tmp/main.go": "editor/1.0.0"}, userAgents)
	assert.Equal(
		t,
		"editor/1.0.0 "+aiPlugin(Cursor{}, ""),
		aiUserAgent("/tmp/main.go", userAgents, "plugin/0.1.0", aiPlugin(Cursor{}, "")),
	)
	assert.Equal(
		t,
		aiPlugin(Cursor{}, "")+" plugin/0.1.0",
		aiUserAgent("/tmp/other.go", userAgents, "plugin/0.1.0", aiPlugin(Cursor{}, "")),
	)
	assert.Equal(
		t,
		heartbeat.UserAgent(ctx, "editor/1.0.0 "+aiPlugin(Cursor{}, "")),
		aiUserAgent(
			"/tmp/rendered.go",
			map[string]string{
				"/tmp/rendered.go": heartbeat.UserAgent(ctx, "editor/1.0.0"),
			},
			"plugin/0.1.0",
			aiPlugin(Cursor{}, ""),
		),
	)
	assert.Equal(
		t,
		aiPlugin(Cursor{}, ""),
		aiUserAgent("/tmp/other.go", userAgents, "", aiPlugin(Cursor{}, "")),
	)
	assert.Equal(
		t,
		"Codex/1.2.3 Claude/1.7196.0 macos-wakatime/5.28.3",
		aiUserAgent("/tmp/other.go", userAgents, "Claude/1.7196.0 macos-wakatime/5.28.3", "Codex/1.2.3"),
	)
	assert.Equal(
		t,
		"Codex/1.2.3 claude-code/2.1.138 claude-code-wakatime/4.1.0",
		aiUserAgent(
			"/tmp/claude.go",
			map[string]string{
				"/tmp/claude.go": "claude-code/2.1.138 claude-code-wakatime/4.1.0",
			},
			"plugin/0.1.0",
			"Codex/1.2.3",
		),
	)
	assert.Equal(
		t,
		heartbeat.UserAgent(ctx, "Codex/1.2.3 Claude/1.7196.0 macos-wakatime/5.28.3"),
		aiUserAgent(
			"/tmp/rendered-claude.go",
			map[string]string{
				"/tmp/rendered-claude.go": heartbeat.UserAgent(ctx, "Claude/1.7196.0 macos-wakatime/5.28.3"),
			},
			"plugin/0.1.0",
			"Codex/1.2.3",
		),
	)
	assert.Equal(
		t,
		"codex/1.2.3 codex-wakatime/1.0.0",
		aiUserAgent(
			"/tmp/codex.go",
			map[string]string{
				"/tmp/codex.go": "codex/1.2.3 codex-wakatime/1.0.0",
			},
			"plugin/0.1.0",
			"Codex/1.2.3",
		),
	)
}

func TestUserAgentKeepsHostEditorAfterModel(t *testing.T) {
	assert.Equal(t, "cursor-agent", canonicalAgentToken("Cursor Agent"))
	assert.Equal(t, "grok-bot", canonicalAgentToken("Grok Bot"))
	assert.Equal(t, "grok-build/1.2.3", canonicalAgentToken("Grok Build/1.2.3"))
	assert.Equal(t, "codex-vscode/0.162.0", canonicalAgentToken("codex-vscode/0.162.0"))
	assert.Equal(t, "Cursor", canonicalAgentToken("Cursor"))

	const cursorPlugin = "cursor/1.128.0 vscode-wakatime/30.2.1"

	assert.Equal(
		t,
		"cursor/1.128.0 cursor-agent vscode-wakatime/30.2.1",
		aiUserAgent("/tmp/main.go", nil, cursorPlugin, "Cursor Agent"),
	)
	assert.Equal(
		t,
		"grok/4.7 cursor/1.128.0 cursor-agent vscode-wakatime/30.2.1",
		userAgentWithPrependedAgent(
			aiUserAgent("/tmp/main.go", nil, cursorPlugin, "Cursor Agent"),
			"grok/4.7",
		),
	)
	assert.Equal(
		t,
		"gpt/5.6-terra cursor/1.128.0 codex-vscode/0.162.0 vscode-wakatime/30.2.1",
		aiUserAgentWithModelAndEditor(
			"/tmp/main.go", nil, cursorPlugin, "gpt-5.6-terra", "", "codex-vscode/0.162.0",
		),
	)
	assert.Equal(
		t,
		"claude/4.6 cursor/1.128.0 claude-code/2.1.45 vscode-wakatime/30.2.1",
		aiUserAgentWithModelAndEditor(
			"/tmp/main.go", nil, cursorPlugin, "claude-4.6", "", "claude-code/2.1.45",
		),
	)
	assert.Equal(
		t,
		"grok/4.5 windsurf/1.0 grok-build/0.2.111",
		aiUserAgentWithModelAndEditor(
			"/tmp/main.go", nil, "windsurf/1.0", "grok-4.5", "", "grok-build/0.2.111",
		),
	)
	assert.Equal(
		t,
		"codex-cli/0.134.0 claude-code/2.1.142 claude-code-wakatime/3.1.6",
		aiUserAgentWithModelAndEditor(
			"/tmp/main.go",
			nil,
			"claude-code/2.1.142 claude-code-wakatime/3.1.6",
			"",
			"",
			"codex-cli/0.134.0",
		),
	)
	assert.Equal(t, "grok-bot", aiUserAgent("/tmp/main.go", nil, "", "Grok Bot"))
	assert.Equal(
		t,
		"cursor/1.128.0 grok-bot vscode-wakatime/30.2.1",
		aiUserAgent("/tmp/main.go", nil, cursorPlugin, "Grok Bot"),
	)
}

func TestPreserveHumanAttributesAppliesConfigOverridesWhenEmpty(t *testing.T) {
	aiHeartbeats := Heartbeats{
		{Entity: "/tmp/main.go", EntityType: heartbeat.FileType},
		{Entity: "Codex session", EntityType: heartbeat.AppType},
	}

	got, _ := preserveHumanAttributes(aiHeartbeats, nil, Config{
		Plugin: "",
		Project: params.ProjectParams{
			BranchAlternate: "mybranch",
			Alternate:       "fallback-project",
			Override:        "myproject",
		},
		Sanitize: params.SanitizeParams{
			ProjectPathOverride: "/path/to/project",
		},
	}, 0)

	require.Len(t, got, 2)

	for _, h := range got {
		assert.Equal(t, "fallback-project", h.ProjectAlternate)
		assert.Equal(t, "myproject", h.ProjectOverride)
		assert.Equal(t, "/path/to/project", h.ProjectPathOverride)
		assert.Equal(t, "mybranch", h.BranchAlternate)
	}
}

func TestPreserveHumanAttributesKeepsExistingProjectOverrides(t *testing.T) {
	aiHeartbeats := Heartbeats{
		{
			Entity:              "Codex session",
			EntityType:          heartbeat.AppType,
			ProjectPathOverride: "/detected/cwd",
			ProjectAlternate:    "alternate",
			ProjectOverride:     "override",
			Project:             heartbeat.PointerTo("myproj"),
		},
	}
	humanHeartbeats := []heartbeat.Heartbeat{
		{Entity: "/tmp/human.go", EntityType: heartbeat.FileType, Time: 100},
	}

	got, _ := preserveHumanAttributes(aiHeartbeats, humanHeartbeats, Config{
		Plugin: "",
		Project: params.ProjectParams{
			Alternate: "fallback-project",
			Override:  "myproject",
		},
		Sanitize: params.SanitizeParams{
			ProjectPathOverride: "/path/to/project",
		},
	}, 0)

	require.Len(t, got, 1)

	for _, h := range got {
		assert.Equal(t, "/detected/cwd", h.ProjectPathOverride)
		assert.Equal(t, "override", h.ProjectOverride)
		assert.Equal(t, "alternate", h.ProjectAlternate)
		assert.Equal(t, heartbeat.PointerTo("myproj"), h.Project)
	}
}

func TestAppHeartbeatEntity(t *testing.T) {
	assert.Equal(t, "Codex rollout-2026-04-02T11-15-29-019d4ec3-83f2-77b2-805a-3a1461effcc7",
		appHeartbeatEntity("Codex", "/tmp/rollout-2026-04-02T11-15-29-019d4ec3-83f2-77b2-805a-3a1461effcc7.jsonl"))
	assert.Equal(t, "Claude session", appHeartbeatEntity("Claude", "session.jsonl"))
	assert.Equal(t, "Cursor composer-1", appHeartbeatEntity("Cursor", "composer-1"))
	assert.Equal(t, "Cursor", appHeartbeatEntity("Cursor", ""))
	assert.Equal(t, "Cursor", appHeartbeatEntity("Cursor", "Cursor.jsonl"))
	assert.Equal(t, "Cursor", appHeartbeatEntity("Cursor", ".jsonl"))
}

func TestCodexSessionIDFromPath(t *testing.T) {
	assert.Equal(t, "019d4ec3-83f2-77b2-805a-3a1461effcc7",
		Codex{}.sessionIDFromPath("/tmp/rollout-2026-04-02T11-15-29-019d4ec3-83f2-77b2-805a-3a1461effcc7.jsonl"))
	assert.Equal(t, "session",
		Codex{}.sessionIDFromPath("/tmp/session.jsonl"))
}

func TestContinueFilePathHandlesWindowsFileURI(t *testing.T) {
	assert.Equal(t, `C:\Users\runner\project`, Continue{}.filePath(`file://C:\Users\runner\project`))
	assert.Equal(t, filepath.FromSlash(`C:/Users/runner/project`), Continue{}.filePath(`file:///C:/Users/runner/project`))
}

func TestGetLastParsedAt(t *testing.T) {
	ctx := context.Background()

	t.Run("errors when viper is missing", func(t *testing.T) {
		parsed, err := getLastParsedAt(ctx, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing viper instance")
		assert.WithinDuration(t, time.Now().Add(-2*time.Minute), parsed, 2*time.Second)
	})

	t.Run("clamps future timestamp", func(t *testing.T) {
		v := viper.New()
		v.Set("internal.ai_logs_last_parsed_at", time.Now().Add(time.Hour).Format(ini.DateFormat))

		before := time.Now()
		parsed, err := getLastParsedAt(ctx, v)
		after := time.Now()

		require.NoError(t, err)
		assert.False(t, parsed.Before(before))
		assert.False(t, parsed.After(after))
	})

	t.Run("keeps default when timestamp is invalid", func(t *testing.T) {
		v := viper.New()
		v.Set("internal.ai_logs_last_parsed_at", "invalid")

		parsed, err := getLastParsedAt(ctx, v)
		require.NoError(t, err)
		assert.WithinDuration(t, time.Now().Add(-2*time.Minute), parsed, 2*time.Second)
	})

	t.Run("defaults to Claude Code release date when value is unset", func(t *testing.T) {
		v := viper.New()

		parsed, err := getLastParsedAt(ctx, v)
		require.NoError(t, err)

		assert.Equal(t, time.Date(2025, time.February, 24, 0, 0, 0, 0, time.UTC), parsed)
	})
}

func TestUpdateLastParsedAt(t *testing.T) {
	ctx := context.Background()

	tmpInternal, err := os.CreateTemp(t.TempDir(), "wakatime-internal")
	require.NoError(t, err)

	defer tmpInternal.Close()

	v := viper.New()
	v.Set("internal-config", tmpInternal.Name())

	expected := time.Date(2026, time.March, 18, 12, 30, 0, 0, time.UTC)

	require.NoError(t, UpdateLastParsedAt(ctx, v, expected))

	writer, err := ini.NewWriter(ctx, v, ini.InternalFilePath)
	require.NoError(t, err)
	require.NoError(t, writer.File.Reload())

	written, err := writer.File.Section("internal").Key("ai_logs_last_parsed_at").TimeFormat(ini.DateFormat)
	require.NoError(t, err)
	assert.Equal(t, expected, written)

	t.Run("preserves fractional seconds", func(t *testing.T) {
		expected := time.Date(2026, time.March, 18, 12, 30, 0, int(500*time.Millisecond), time.UTC)

		require.NoError(t, UpdateLastParsedAt(ctx, v, expected))
		require.NoError(t, writer.File.Reload())

		written, err := writer.File.Section("internal").Key("ai_logs_last_parsed_at").TimeFormat(ini.DateFormat)
		require.NoError(t, err)
		assert.Equal(t, expected, written)
	})

	t.Run("errors when viper is missing", func(t *testing.T) {
		err := UpdateLastParsedAt(ctx, nil, expected)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing viper instance")
	})

	t.Run("errors when write fails", func(t *testing.T) {
		v := viper.New()
		v.Set("internal-config", filepath.Join(t.TempDir(), "missing-dir", "wakatime-internal"))

		err := UpdateLastParsedAt(ctx, v, expected)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to parse internal config file")
	})
}

func TestHeartbeatTime(t *testing.T) {
	expected := time.Date(2026, time.March, 18, 12, 30, 0, int(500*time.Millisecond), time.UTC)

	got := heartbeatTime(float64(expected.Unix()) + 0.5)

	assert.Equal(t, expected, got)
}

func TestHeartbeatTimeInvalidAndRounded(t *testing.T) {
	assert.True(t, heartbeatTime(math.NaN()).IsZero())
	assert.True(t, heartbeatTime(math.Inf(1)).IsZero())
	assert.Equal(
		t,
		time.Unix(11, 0).UTC(),
		heartbeatTime(10.9999999999),
	)
}

func TestMinMaxAIHeartbeatTimesBranches(t *testing.T) {
	minimum, maximum := minMaxAIHeartbeatTimes(Heartbeats{
		{Time: 10},
		{Time: 5},
		{Time: 15},
	})

	assert.Equal(t, float64(5), minimum)
	assert.Equal(t, float64(15), maximum)
}

func TestUserAgentProductFields(t *testing.T) {
	assert.Nil(t, userAgentProductFields(""))
	assert.Nil(t, userAgentProductFields("wakatime/1.0"))
	assert.Equal(t, []string{"plugin/1.0"}, userAgentProductFields("wakatime/1.0 (os) go1 plugin/1.0"))
	assert.Equal(t, []string{"plugin/1.0"}, userAgentProductFields("plugin/1.0"))
	assert.False(t, userAgentHasToken("", "plugin/1.0"))
	assert.False(t, userAgentHasToken("plugin/1.0", ""))
	assert.True(t, userAgentHasToken("plugin/1.0", "plugin/1.0"))
	assert.Empty(t, aiAgentUserAgentToken(""))
	assert.Empty(t, aiAgentUserAgentToken("bad/-"))
	assert.Equal(t, "agent/1.2.3", aiAgentUserAgentToken("agent-1.2.3"))
	assert.Equal(t, "agent", aiAgentUserAgentToken("agent"))
}

func TestAddIntPointers(t *testing.T) {
	one := 1
	two := 2

	assert.Equal(t, &one, addIntPointers(nil, &one))
	assert.Equal(t, &one, addIntPointers(&one, nil))

	got := addIntPointers(&one, &two)
	require.NotNil(t, got)
	assert.Equal(t, 3, *got)
}

func TestClaudeHelpers(t *testing.T) {
	t.Run("json unmarshal panic returns error", func(t *testing.T) {
		var target panicJSONUnmarshaler

		err := claudeJSONUnmarshal([]byte(`{"bad":true}`), &target)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "json decoder panicked: boom")
	})

	t.Run("content unmarshal and line counting", func(t *testing.T) {
		var str contentValue
		require.NoError(t, json.Unmarshal([]byte(`"first\nsecond"`), &str))
		assert.Equal(t, 2, str.lineChanges())

		var arr contentValue
		require.NoError(t, json.Unmarshal([]byte(`[{"text":"first\nsecond"},"third"]`), &arr))
		assert.Equal(t, 3, arr.lineChanges())

		var unsupported contentValue
		require.NoError(t, json.Unmarshal([]byte(`{"bad":true}`), &unsupported))
		assert.Equal(t, 0, ((*contentValue)(nil)).lineChanges())
		assert.Equal(t, 0, (&contentValue{}).lineChanges())
	})

	t.Run("tool use result supports object string and unknown shapes", func(t *testing.T) {
		var object toolUseResultValue
		require.NoError(t, json.Unmarshal([]byte(`{"filePath":"/tmp/main.go"}`), &object))
		require.NotNil(t, object.Object)
		assert.Equal(t, "/tmp/main.go", *object.Object.FilePath)

		var str toolUseResultValue
		require.NoError(t, json.Unmarshal([]byte(`"plain string result"`), &str))
		require.NotNil(t, str.String)
		assert.Equal(t, "plain string result", *str.String)

		var unsupported toolUseResultValue
		require.NoError(t, json.Unmarshal([]byte(`123`), &unsupported))
		assert.Nil(t, unsupported.Object)
		assert.Nil(t, unsupported.String)

		var list toolUseResultValue
		require.NoError(t, json.Unmarshal([]byte(`[{"type":"text","text":"ok"}]`), &list))
		assert.Nil(t, list.Object)
		assert.Nil(t, list.String)
		require.NotNil(t, list.Array)
		assert.Equal(t, 1, list.Array.lineChanges())
	})

	t.Run("file path and line changes resolve expected sources", func(t *testing.T) {
		parser := Claude{}

		assert.Equal(t, "/tmp/direct.go", parser.getFilePath(toolUseResult{
			FilePath: heartbeat.PointerTo("/tmp/direct.go"),
		}))
		assert.Equal(t, "/tmp/nested.go", parser.getFilePath(toolUseResult{
			File: &toolUseResultFile{FilePath: heartbeat.PointerTo("/tmp/nested.go")},
		}))
		assert.Equal(t, "", parser.getFilePath(toolUseResult{}))
		assert.Equal(t, filepath.Dir("/tmp/direct.go"), parser.projectPath(claudeLogLine{
			ToolUseResult: &toolUseResultValue{
				Object: &toolUseResult{FilePath: heartbeat.PointerTo("/tmp/direct.go")},
			},
		}, true))
		assert.Equal(t, "", parser.projectPath(claudeLogLine{
			ToolUseResult: &toolUseResultValue{
				Object: &toolUseResult{FilePath: heartbeat.PointerTo("/tmp/direct.go")},
			},
		}, false))
		assert.Equal(t, "/workspace", parser.projectPath(claudeLogLine{
			Cwd: heartbeat.PointerTo("/workspace"),
		}, false))
		assert.Equal(t, "", parser.projectPath(claudeLogLine{}, true))

		assert.Equal(t, 1, parser.lineChanges(toolUseResult{
			StructuredPatch: &[]structuredPatch{{OldLines: 1, NewLines: 2}},
		}))
		assert.Equal(t, 1, parser.lineChanges(toolUseResult{
			OldString: heartbeat.PointerTo("one"),
			NewString: heartbeat.PointerTo("one\ntwo"),
		}))
		assert.Equal(t, 2, parser.lineChanges(toolUseResult{
			Content: &contentValue{String: heartbeat.PointerTo("one\ntwo")},
		}))
		// File subfield represents a read result; line changes should be zero.
		assert.Equal(t, 0, parser.lineChanges(toolUseResult{
			File: &toolUseResultFile{Content: &contentValue{String: heartbeat.PointerTo("one\ntwo\nthree")}},
		}))
		// Create: originalFile is empty string, content at top level should count.
		assert.Equal(t, 2, parser.lineChanges(toolUseResult{
			Content:      &contentValue{String: heartbeat.PointerTo("one\ntwo")},
			OriginalFile: heartbeat.PointerTo(""),
		}))
		assert.Equal(t, 0, parser.lineChanges(toolUseResult{
			Content:      &contentValue{String: heartbeat.PointerTo("one")},
			OriginalFile: heartbeat.PointerTo("before"),
		}))
		assert.Equal(t, 1, parser.appLineChanges(&toolUseResultValue{
			String: heartbeat.PointerTo("summary"),
		}))
		assert.Equal(t, 2, parser.appLineChanges(&toolUseResultValue{
			Object: &toolUseResult{
				Content: &contentValue{String: heartbeat.PointerTo("one\ntwo")},
			},
		}))
		assert.Equal(t, 3, parser.appLineChanges(&toolUseResultValue{
			Object: &toolUseResult{
				Stdout:   &contentValue{String: heartbeat.PointerTo("one\ntwo")},
				CodeText: &contentValue{String: heartbeat.PointerTo("three")},
			},
		}))
		assert.Equal(t, 0, parser.appLineChanges(&toolUseResultValue{
			Object: &toolUseResult{
				FilePath: heartbeat.PointerTo("/tmp/skip.go"),
				Content:  &contentValue{String: heartbeat.PointerTo("one\ntwo")},
			},
		}))
		assert.Equal(t, 3, countStringLines("one\ntwo\nthree"))
	})
}

func TestCodexHelpers(t *testing.T) {
	timestamp := time.Date(2026, 3, 28, 12, 0, 0, 0, time.UTC)
	parser := Codex{}
	agentVersion := codexAgentVersion("gpt-1.2.3", "")

	assert.Nil(t, parser.getHeartbeats(
		timestamp,
		"session.jsonl",
		"session",
		"1.2.3",
		agentVersion,
		"",
		"/workspace",
		nil,
		"",
		codexPayload{},
		heartbeat.AITokens{},
	))
	assert.Nil(t, parser.getHeartbeats(
		timestamp,
		"session.jsonl",
		"session",
		"1.2.3",
		agentVersion,
		"",
		"/workspace",
		nil,
		"",
		codexPayload{
			Name:  heartbeat.PointerTo("not_apply_patch"),
			Input: heartbeat.PointerTo("*** Update File: pkg/main.go\n+one"),
		},
		heartbeat.AITokens{},
	))

	userHeartbeats := parser.getHeartbeats(
		timestamp,
		"session.jsonl",
		"session",
		"1.2.3",
		agentVersion,
		"",
		"/workspace",
		nil,
		"plugin/0.1.0",
		codexPayload{
			Type: heartbeat.PointerTo("message"),
			Role: heartbeat.PointerTo("user"),
			Content: []codexContentItem{
				{Type: "input_text", Text: "Please implement this"},
			},
		},
		heartbeat.AITokens{},
	)
	require.Len(t, userHeartbeats, 1)
	assert.Equal(t, "session.jsonl", userHeartbeats[0].Entity)
	assert.Equal(t, heartbeat.AppType, userHeartbeats[0].EntityType)
	assert.Nil(t, userHeartbeats[0].AILineChanges)
	require.NotNil(t, userHeartbeats[0].IsWrite)
	assert.False(t, *userHeartbeats[0].IsWrite)
	assert.Contains(t, userHeartbeats[0].UserAgent, "gpt/1.2.3")

	assistantHeartbeats := parser.getHeartbeats(
		timestamp,
		"session.jsonl",
		"session",
		"1.2.3",
		agentVersion,
		"",
		"/workspace",
		nil,
		"plugin/0.1.0",
		codexPayload{
			Type: heartbeat.PointerTo("message"),
			Role: heartbeat.PointerTo("assistant"),
			Content: []codexContentItem{
				{Type: "output_text", Text: "I am on it"},
			},
		},
		heartbeat.AITokens{},
	)
	require.Len(t, assistantHeartbeats, 1)
	assert.Equal(t, "session.jsonl", assistantHeartbeats[0].Entity)
	assert.Equal(t, heartbeat.AppType, assistantHeartbeats[0].EntityType)
	assert.Nil(t, assistantHeartbeats[0].AILineChanges)
	require.NotNil(t, assistantHeartbeats[0].IsWrite)
	assert.False(t, *assistantHeartbeats[0].IsWrite)

	heartbeats := parser.getHeartbeats(
		timestamp,
		"session.jsonl",
		"session",
		"1.2.3",
		agentVersion,
		"",
		"/workspace",
		nil,
		"plugin/0.1.0",
		codexPayload{
			Name: heartbeat.PointerTo("apply_patch"),
			Input: heartbeat.PointerTo(
				"*** Update File: pkg/main.go\n+one\n-two\n*** Add File: /tmp/extra.go\n+alpha\n+beta",
			),
		},
		heartbeat.AITokens{LastInput: 10, LastOutput: 5, CurrentInput: 20, CurrentOutput: 8},
	)
	require.Len(t, heartbeats, 2)
	assert.Equal(t, filepath.Join("/workspace", "pkg/main.go"), heartbeats[0].Entity)
	require.NotNil(t, heartbeats[0].AILineChanges)
	assert.Equal(t, 0, *heartbeats[0].AILineChanges)
	assert.EqualValues(t, 10, heartbeats[0].AIInputTokens)
	assert.EqualValues(t, 3, heartbeats[0].AIOutputTokens)
	assert.Contains(t, heartbeats[0].UserAgent, "gpt/1.2.3")

	assert.Equal(t, "/tmp/extra.go", heartbeats[1].Entity)
	require.NotNil(t, heartbeats[1].AILineChanges)
	assert.Equal(t, 2, *heartbeats[1].AILineChanges)
	assert.Zero(t, heartbeats[1].AIInputTokens)
	assert.Zero(t, heartbeats[1].AIOutputTokens)

	execHeartbeats := parser.getHeartbeats(
		timestamp,
		"session.jsonl",
		"session",
		"1.2.3",
		agentVersion,
		"",
		"/workspace",
		nil,
		"plugin/0.1.0",
		codexPayload{
			Type: heartbeat.PointerTo("custom_tool_call"),
			Name: heartbeat.PointerTo("exec"),
			Input: heartbeat.PointerTo(
				`const patch = "*** Begin Patch\n*** Update File: pkg/main.go\n+one\n-two` +
					`\n*** Add File: pkg/extra.go\n+alpha\n+beta\n*** End Patch";` +
					` text(await tools.apply_patch(patch));`,
			),
		},
		heartbeat.AITokens{},
	)
	require.Len(t, execHeartbeats, 2)
	assert.Equal(t, filepath.Join("/workspace", "pkg/main.go"), execHeartbeats[0].Entity)
	require.NotNil(t, execHeartbeats[0].AILineChanges)
	assert.Equal(t, 0, *execHeartbeats[0].AILineChanges)
	assert.Equal(t, filepath.Join("/workspace", "pkg/extra.go"), execHeartbeats[1].Entity)
	require.NotNil(t, execHeartbeats[1].AILineChanges)
	assert.Equal(t, 2, *execHeartbeats[1].AILineChanges)

	mixedEscapingHeartbeats := parser.getHeartbeats(
		timestamp,
		"session.jsonl",
		"session",
		"1.2.3",
		agentVersion,
		"",
		"/workspace",
		nil,
		"plugin/0.1.0",
		codexPayload{
			Type: heartbeat.PointerTo("custom_tool_call"),
			Name: heartbeat.PointerTo("exec"),
			Input: heartbeat.PointerTo(
				"const patch = \"*** Begin Patch\\n*** Update File: pkg/escaped.go\\n" +
					"+const pattern = /foo\\/bar/;\n*** End Patch\"; tools.apply_patch(patch);",
			),
		},
		heartbeat.AITokens{},
	)
	require.Len(t, mixedEscapingHeartbeats, 1)
	assert.Equal(t, filepath.Join("/workspace", "pkg/escaped.go"), mixedEscapingHeartbeats[0].Entity)
	require.NotNil(t, mixedEscapingHeartbeats[0].AILineChanges)
	assert.Equal(t, 1, *mixedEscapingHeartbeats[0].AILineChanges)

	moveHeartbeats := parser.getHeartbeats(
		timestamp,
		"session.jsonl",
		"session",
		"1.2.3",
		agentVersion,
		"",
		"/workspace",
		nil,
		"plugin/0.1.0",
		codexPayload{
			Name: heartbeat.PointerTo("apply_patch"),
			Input: heartbeat.PointerTo(
				"*** Update File: pkg/old.go\n*** Move to: pkg/new.go\n+one\n-two",
			),
		},
		heartbeat.AITokens{},
	)
	require.Len(t, moveHeartbeats, 1)
	assert.Equal(t, filepath.Join("/workspace", "pkg/new.go"), moveHeartbeats[0].Entity)
	require.NotNil(t, moveHeartbeats[0].AILineChanges)
	assert.Equal(t, 0, *moveHeartbeats[0].AILineChanges)

	assert.Nil(t, codexPatchInputs(codexPayload{
		Name:  heartbeat.PointerTo("exec"),
		Input: heartbeat.PointerTo(`const example = "*** Begin Patch";`),
	}))

	assert.Equal(t, filepath.Join("/workspace", "pkg/main.go"), codexFilePath("/workspace", "*** Update File: pkg/main.go"))
	assert.Equal(t, "/tmp/main.go", codexFilePath("/workspace", "*** Add File: /tmp/main.go"))
	assert.Equal(t, "", codexFilePath("/workspace", "*** Move to: pkg/main.go"))
	assert.Equal(t, filepath.Join("/workspace", "pkg/main.go"), codexMoveFilePath("/workspace", "*** Move to: pkg/main.go"))
}

func TestOpenCodePatchHeartbeats_Move(t *testing.T) {
	workspace := t.TempDir()
	newPath := filepath.Join(workspace, "pkg", "new.go")

	got := (OpenCode{}).patchHeartbeats(
		"1.2.3",
		"gpt-5.2",
		"session",
		workspace,
		"*** Update File: pkg/old.go\n*** Move to: pkg/new.go\n+one\n-two",
		time.Unix(1740000000, 0),
	)
	require.Len(t, got, 1)
	assert.Equal(t, newPath, got[0].Entity)
	require.NotNil(t, got[0].AILineChanges)
	assert.Zero(t, *got[0].AILineChanges)
}

func TestRooToolResultOutcome(t *testing.T) {
	handled, succeeded := rooToolResultOutcome(
		"[write_to_file for 'main.go'] Result:\n\nThe content was successfully saved to main.go.",
		rooToolAsk{Tool: "writeToFile"},
	)
	assert.True(t, handled)
	assert.True(t, succeeded)

	handled, succeeded = rooToolResultOutcome(
		"[apply_diff for 'main.go'] Result:\n\nUnable to apply diff to file",
		rooToolAsk{Tool: "appliedDiff"},
	)
	assert.True(t, handled)
	assert.False(t, succeeded)

	handled, succeeded = rooToolResultOutcome(
		"Unrelated API request",
		rooToolAsk{Tool: "appliedDiff"},
	)
	assert.False(t, handled)
	assert.False(t, succeeded)
}

func TestPreserveAttributesMutatesAIHeartbeats(t *testing.T) {
	project := "sample-project"
	branch := "main"
	language := "Go"
	lines := 120
	projectRootCount := 2

	aiHeartbeats := []heartbeat.Heartbeat{
		{Entity: "/tmp/main.go", Time: 100, UserAgent: "Codex/0.116.0-alpha.1"},
	}
	humanHeartbeats := []heartbeat.Heartbeat{
		{
			Entity:              "/tmp/main.go",
			Project:             &project,
			ProjectAlternate:    project,
			Branch:              &branch,
			BranchAlternate:     branch,
			Language:            &language,
			LanguageAlternate:   language,
			Lines:               &lines,
			ProjectOverride:     "override-project",
			ProjectPath:         "/tmp/project",
			ProjectPathOverride: "/tmp/override-project",
			ProjectRootCount:    &projectRootCount,
			Time:                99,
		},
	}

	got, _ := preserveHumanAttributes(aiHeartbeats, humanHeartbeats, Config{}, 0)

	require.Len(t, got, 1)
	assert.Same(t, &aiHeartbeats[0], &got[0])
	assert.Equal(t, &project, got[0].Project)
	assert.Equal(t, project, got[0].ProjectAlternate)
	assert.Equal(t, &branch, got[0].Branch)
	assert.Equal(t, branch, got[0].BranchAlternate)
	assert.Equal(t, &language, got[0].Language)
	assert.Equal(t, language, got[0].LanguageAlternate)
	assert.Equal(t, &lines, got[0].Lines)
	assert.Equal(t, "override-project", got[0].ProjectOverride)
	assert.Equal(t, "/tmp/project", got[0].ProjectPath)
	assert.Equal(t, "/tmp/override-project", got[0].ProjectPathOverride)
	assert.Equal(t, &projectRootCount, got[0].ProjectRootCount)
	assert.Equal(t, "Codex/0.116.0-alpha.1", got[0].UserAgent)

	assert.Equal(t, &project, aiHeartbeats[0].Project)
	assert.Equal(t, branch, aiHeartbeats[0].BranchAlternate)
	assert.Equal(t, "/tmp/project", aiHeartbeats[0].ProjectPath)
	assert.Equal(t, "Codex/0.116.0-alpha.1", aiHeartbeats[0].UserAgent)
}

func TestPreserveAttributes_AppHeartbeatFallsBackToHumanProjectFolder(t *testing.T) {
	aiHeartbeats := []heartbeat.Heartbeat{
		{
			Entity:     "session.jsonl",
			EntityType: heartbeat.AppType,
			Time:       100,
		},
	}
	humanHeartbeats := []heartbeat.Heartbeat{
		{
			Entity:              "/tmp/main.go",
			EntityType:          heartbeat.FileType,
			ProjectPath:         "/tmp/project",
			ProjectPathOverride: "/tmp/project-override",
			Time:                99,
		},
	}

	got, _ := preserveHumanAttributes(aiHeartbeats, humanHeartbeats, Config{}, 0)

	require.Len(t, got, 1)
	assert.Equal(t, "/tmp/project-override", got[0].ProjectPathOverride)
	assert.Equal(t, "", got[0].ProjectPath)
}
