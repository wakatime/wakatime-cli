package ai

import (
	"context"
	"path/filepath"
	"strings"
)

// OMP contains parameters for detecting heartbeats from OMP logs.
type OMP ParserConfig

// Parse parses OMP logs for AI heartbeats.
func (g OMP) Parse(ctx context.Context) (Heartbeats, error) {
	home, err := aiUserHome(ctx)
	if err != nil {
		return nil, err
	}

	root := filepath.Join(home, ".omp", "agent", "sessions")

	return parseGenericAIProvider(ctx, genericAIProvider{
		parser: g, config: ParserConfig(g), roots: []string{root}, extensions: stringSet(".jsonl"),
		newJSONLEventParser: newOMPEventParser,
	})
}

// Name returns the OMP parser name.
func (OMP) Name() string { return "OMP" }

type ompWrite struct {
	path  string
	lines int
}

func ompWriteCall(block any) (string, ompWrite) {
	call, _ := block.(map[string]any)
	if call["type"] != "toolCall" || call["name"] != "write" {
		return "", ompWrite{}
	}

	id, _ := call["id"].(string)
	args, _ := call["arguments"].(map[string]any)
	path, _ := args["path"].(string)

	content, ok := args["content"].(string)
	if id == "" || path == "" || !ok {
		return "", ompWrite{}
	}

	var lines int
	if content != "" {
		lines = countStringLines(strings.TrimSuffix(content, "\n"))
	}

	return id, ompWrite{path: path, lines: lines}
}

// OMP puts the file contents in the call and the resolved path in the
// result. Keep only the path and line count, scoped to one transcript.
func newOMPEventParser() func(any) genericAIEvent {
	pending := make(map[string]ompWrite)

	return func(value any) genericAIEvent {
		event := genericAIEventFromValue(value)
		entry, _ := value.(map[string]any)
		message, _ := entry["message"].(map[string]any)

		switch message["role"] {
		case "assistant":
			blocks, _ := message["content"].([]any)
			for _, block := range blocks {
				id, call := ompWriteCall(block)
				if id == "" {
					continue
				}

				pending[id] = call
				if event.toolName == "write" && event.filePath == call.path {
					// Emit the file heartbeat once, at the result's timestamp.
					event.filePath = ""
				}
			}
		case "toolResult":
			id, _ := message["toolCallId"].(string)
			call, ok := pending[id]
			delete(pending, id)

			if !ok || message["toolName"] != "write" || message["isError"] != false {
				return event
			}

			details, _ := message["details"].(map[string]any)
			resolved, _ := details["resolvedPath"].(string)

			event.filePath = firstNonEmptyString(resolved, event.filePath, call.path)
			if event.lineChanges == nil {
				event.lineChanges = &call.lines
			}
		}

		return event
	}
}
