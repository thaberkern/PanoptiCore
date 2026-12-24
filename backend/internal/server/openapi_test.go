package server

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/assert/yaml"
	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/api"
)

// TestOpenAPIContract checks that the document is valid YAML, that all references
// resolve and that every route of SPEC-0025, SPEC-0026 and SPEC-0027 is described.
func TestOpenAPIContract(t *testing.T) {
	raw := string(api.OpenAPIV1YAML)
	var doc map[string]any
	require.NoError(t, yaml.Unmarshal([]byte(raw), &doc))

	for _, ref := range regexp.MustCompile(`"#/([^"]+)"`).FindAllStringSubmatch(raw, -1) {
		var node any = doc
		for _, part := range strings.Split(ref[1], "/") {
			next, _ := node.(map[string]any)
			node = next[part]
		}
		assert.NotNil(t, node, "unresolved reference %s", ref[1])
	}

	paths, _ := doc["paths"].(map[string]any)
	route := regexp.MustCompile(`"(GET|POST|PUT|PATCH|DELETE) /api/v1(/[^"]*)"`)
	files, err := filepath.Glob("handlers_[rt]*.go")
	require.NoError(t, err)
	require.Len(t, files, 3)
	for _, file := range files {
		source, err := os.ReadFile(file)
		require.NoError(t, err)
		for _, match := range route.FindAllStringSubmatch(string(source), -1) {
			operations, _ := paths[match[2]].(map[string]any)
			assert.Contains(t, operations, strings.ToLower(match[1]), "%s is not described", match[2])
		}
	}
}
