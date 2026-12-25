package deps_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/wakatime/wakatime-cli/pkg/deps"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParserRust_Parse(t *testing.T) {
	parser := deps.ParserRust{}

	dependencies, err := parser.Parse(t.Context(), "testdata/rust.rs")
	require.NoError(t, err)

	assert.Equal(t, []string{
		"proc_macro",
		"phrases",
		"syn",
		"quote",
	}, dependencies)
}

func TestParserRust_Parse_NoExtern(t *testing.T) {
	entity := filepath.Join(t.TempDir(), "main.rs")
	require.NoError(t, os.WriteFile(entity, []byte("use std::fs;\n\nfn main() {}\n"), 0600))

	parser := deps.ParserRust{}

	dependencies, err := parser.Parse(t.Context(), entity)
	require.NoError(t, err)

	assert.Equal(t, []string{}, dependencies)
}
