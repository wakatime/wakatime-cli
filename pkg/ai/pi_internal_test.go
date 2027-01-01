package ai

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPiMessageContentUnmarshal(t *testing.T) {
	tests := map[string]struct {
		Input    string
		Expected piMessageContent
	}{
		"string": {
			Input:    `"hello world"`,
			Expected: piMessageContent{{Type: "text", Text: "hello world"}},
		},
		"empty string": {
			Input:    `""`,
			Expected: nil,
		},
		"null": {
			Input:    `null`,
			Expected: nil,
		},
		"empty array": {
			Input:    `[]`,
			Expected: piMessageContent{},
		},
		"array": {
			Input: `[{"type":"text","text":"hi"},{"type":"toolCall","name":"read","arguments":{"path":"a.go"}}]`,
			Expected: piMessageContent{
				{Type: "text", Text: "hi"},
				{Type: "toolCall", Name: "read", Arguments: map[string]interface{}{"path": "a.go"}},
			},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			got := piMessageContent{{Type: "text", Text: "stale"}}

			require.NoError(t, json.Unmarshal([]byte(test.Input), &got))
			assert.Equal(t, test.Expected, got)
		})
	}
}

func TestPiMessageContentUnmarshalInvalid(t *testing.T) {
	tests := map[string]string{
		"object": `{"type":"text"}`,
		"number": `123`,
	}

	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			initial := piMessageContent{{Type: "text", Text: "keep"}}
			got := initial

			require.Error(t, json.Unmarshal([]byte(input), &got))
			assert.Equal(t, initial, got)
		})
	}
}
