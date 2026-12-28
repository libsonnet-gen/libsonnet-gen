package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSave(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "app.libsonnet-gen.json")
	require.NoError(t, os.WriteFile(file, []byte(`{"specs":[{"output":"1.0.0","crds":["a"]}]}`), 0o640))

	_, err := Save(file, []byte(`{"specs":[]}`))
	require.ErrorContains(t, err, "not written")
	assert.Equal(t, `{"specs":[{"output":"1.0.0","crds":["a"]}]}`, string(mustRead(t, file)))

	cfg, err := Save(file, []byte(`{"specs":[{"output":"1.0.1","crds":["a"]}]}`))
	require.NoError(t, err)
	assert.Equal(t, "app", cfg.LibName)
	assert.Equal(t, dir, cfg.Dir)
	assert.Equal(t, `{"specs":[{"output":"1.0.1","crds":["a"]}]}`, string(mustRead(t, file)))
	info, err := os.Stat(file)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o640), info.Mode().Perm())
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, entries, 1, "no temporary file is left behind")
}

func mustRead(t *testing.T, file string) []byte {
	t.Helper()
	data, err := os.ReadFile(file)
	require.NoError(t, err)
	return data
}
