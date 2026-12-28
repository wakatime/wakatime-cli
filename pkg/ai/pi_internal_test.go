package ai

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPiWriteLineChanges(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
		want    int
	}{
		{"empty", "", 0},
		{"no final newline", "one\ntwo", 2},
		{"final newline", strings.Repeat("line\n", 11), 11},
		{"CRLF", "one\r\ntwo\r\n", 2},
		{"blank line", "\n", 1},
		{"trailing blank line", "one\n\n", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, write := (Pi{}).toolLineChanges("write", piMessage{}, map[string]interface{}{"content": tc.content})
			assert.True(t, write)
			assert.Equal(t, tc.want, got)
		})
	}
}
