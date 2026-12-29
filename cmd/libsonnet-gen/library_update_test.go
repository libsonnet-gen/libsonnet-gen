package cmd

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/libsonnet-gen/libsonnet-gen/pkg/config"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/discovery"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/lock"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/source/fetch"
)

type githubTransport struct {
	base *url.URL
	next http.RoundTripper
}

func (t githubTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	u := *req.URL
	clone.URL = &u
	if u.Host == "github.com" || u.Host == "raw.githubusercontent.com" {
		u.Scheme = t.base.Scheme
		u.Host = t.base.Host
	}
	return t.next.RoundTrip(clone)
}

func TestUpdateConfig(t *testing.T) {
	crd, err := os.ReadFile(testdata(t, "widgets.crd.yaml"))
	require.NoError(t, err)
	var mu sync.RWMutex
	versions := []string{"1.1.0", "1.0.1", "1.0.0"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.RLock()
		defer mu.RUnlock()
		switch {
		case r.URL.Path == "/repos/o/r/git/matching-refs/tags" || r.URL.Path == "/repos/good/r/git/matching-refs/tags":
			var refs strings.Builder
			refs.WriteByte('[')
			for i, v := range versions {
				if i > 0 {
					refs.WriteByte(',')
				}
				fmt.Fprintf(&refs, `{"ref":"refs/tags/v%s"}`, v)
			}
			refs.WriteByte(']')
			_, _ = w.Write([]byte(refs.String()))
		case strings.HasPrefix(r.URL.Path, "/repos/o/r/releases/tags/"), strings.HasPrefix(r.URL.Path, "/repos/good/r/releases/tags/"):
			fmt.Fprint(w, `{"assets":[{"name":"crds.yaml"}]}`)
		case strings.HasPrefix(r.URL.Path, "/good/r/releases/download/"):
			_, _ = w.Write(crd)
		case strings.HasPrefix(r.URL.Path, "/o/r/releases/download/"):
			version := strings.Split(r.URL.Path, "/")[5]
			if version == "v1.2.0" {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write(crd)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	base, err := url.Parse(server.URL)
	require.NoError(t, err)
	oldTransport := http.DefaultTransport
	http.DefaultTransport = githubTransport{base: base, next: oldTransport}
	t.Cleanup(func() { http.DefaultTransport = oldTransport })
	oldLister := newReleaseLister
	newReleaseLister = func() *discovery.ReleaseLister {
		return &discovery.ReleaseLister{APIBaseURL: server.URL, Client: fetch.Default()}
	}
	t.Cleanup(func() { newReleaseLister = oldLister })

	root := t.TempDir()
	t.Chdir(root)
	dir := filepath.Join(root, "libs", "app")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	file := filepath.Join(dir, "app.libsonnet-gen.json")
	original := `{
  "description": "app library",
  "specs": [
    {
      "output": "1.0.0",
      "crds": ["https://github.com/o/r/releases/download/v1.0.0/crds.yaml"]
    }
  ]
}
`
	require.NoError(t, os.WriteFile(file, []byte(original), 0o644))

	_, stderr, err := run(t, "update", "--config", "libs/*/*.libsonnet-gen.json")
	require.NoError(t, err, stderr)
	edited := readFile(t, file)
	assert.Contains(t, edited, `"description": "app library"`)
	assert.Contains(t, edited, `"output": "1.1.0"`)
	assert.Contains(t, edited, `"output": "1.0.1"`)
	assert.NotContains(t, edited, "1.0.0")
	cfg, err := config.Load(file)
	require.NoError(t, err)
	require.Len(t, cfg.Specs, 2)
	assert.Equal(t, "1.1.0", cfg.Specs[0].Output)
	assert.Equal(t, "1.0.1", cfg.Specs[1].Output)
	assert.FileExists(t, filepath.Join(dir, "1.1.0", "main.libsonnet"))
	assert.FileExists(t, filepath.Join(dir, "1.0.1", "main.libsonnet"))

	lk, err := lock.Read(dir)
	require.NoError(t, err)
	require.Contains(t, lk.Libraries, "app")
	assert.ElementsMatch(t, []string{"1.1.0", "1.0.1"}, mapKeys(lk.Libraries["app"].Versions))
	for version, entry := range lk.Libraries["app"].Versions {
		assert.Contains(t, entry.Fetched, "https://github.com/o/r/releases/download/v"+version+"/crds.yaml")
	}

	_, stderr, err = run(t, "update", "--config", file)
	require.NoError(t, err, stderr)
	assert.Contains(t, stderr, "up to date")
	assert.Equal(t, edited, readFile(t, file))
	beforeLock := readFile(t, filepath.Join(dir, lock.FileName))

	mu.Lock()
	versions = []string{"1.2.0", "1.1.0", "1.0.1", "1.0.0"}
	mu.Unlock()
	_, stderr, err = run(t, "update", "--config", file)
	require.ErrorContains(t, err, "app")
	assert.Contains(t, stderr, "config restored")
	assert.Equal(t, edited, readFile(t, file), "failed generation restores the config")
	assert.Equal(t, beforeLock, readFile(t, filepath.Join(dir, lock.FileName)), "failed generation preserves the lock")

	goodDir := filepath.Join(root, "libs", "good")
	require.NoError(t, os.MkdirAll(goodDir, 0o755))
	goodFile := filepath.Join(goodDir, "good.libsonnet-gen.json")
	goodConfig := `{"specs":[{"output":"1.1.0","crds":["https://github.com/good/r/releases/download/v1.1.0/crds.yaml"]}]}`
	require.NoError(t, os.WriteFile(goodFile, []byte(goodConfig), 0o644))
	_, _, err = run(t, "update", "--config", "libs/*/*.libsonnet-gen.json")
	require.ErrorContains(t, err, "app", "the broken library is reported")
	assert.Contains(t, readFile(t, goodFile), `"output": "1.2.0"`, "the other library still updates")
	assert.FileExists(t, filepath.Join(goodDir, lock.FileName))
	assert.Equal(t, edited, readFile(t, file), "the failed library remains restored")

	_, _, err = run(t, "update", "--config", file, "app")
	require.ErrorContains(t, err, "--config already selects the libraries")
	_, _, err = run(t, "update", "--config", file, "--manifest", "libsonnet-gen.json")
	require.ErrorContains(t, err, "mutually exclusive")
	_, _, err = run(t, "update", "--config", "libs/nope/*.libsonnet-gen.json")
	require.ErrorContains(t, err, "no such file")
}

func mapKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	return keys
}

func TestUpdateConfigDiscover(t *testing.T) {
	crd, err := os.ReadFile(testdata(t, "widgets.crd.yaml"))
	require.NoError(t, err)
	var mu sync.RWMutex
	releasesJSON := `[{"tag_name": "v1.0.0", "assets": [{"name": "crds.yaml"}]}]`
	failDownload := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.RLock()
		rel := releasesJSON
		fail := failDownload
		mu.RUnlock()
		switch {
		case r.URL.Path == "/repos/o/r/releases":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(rel))
		case strings.HasPrefix(r.URL.Path, "/o/r/releases/download/"):
			if fail {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write(crd)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	base, err := url.Parse(server.URL)
	require.NoError(t, err)
	oldTransport := http.DefaultTransport
	http.DefaultTransport = apiRedirectTransport{base: base, next: oldTransport}
	t.Cleanup(func() { http.DefaultTransport = oldTransport })

	root := t.TempDir()
	t.Chdir(root)
	dir := filepath.Join(root, "libs", "disc")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	file := filepath.Join(dir, "disc.libsonnet-gen.json")
	cfg := `{"groups": "example.com", "discover": {"type": "github", "repo": "https://github.com/o/r", "assets": ["crds.yaml"], "versionLimit": 1}}`
	require.NoError(t, os.WriteFile(file, []byte(cfg), 0o644))

	// First run creates lock and output.
	_, stderr, err := run(t, "update", "--config", file)
	require.NoError(t, err, stderr)
	assert.Contains(t, stderr, "lock -> v1.0.0")
	assert.FileExists(t, filepath.Join(dir, "1.0.0", "main.libsonnet"))
	lk, err := lock.Read(dir)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"1.0.0"}, mapKeys(lk.Libraries["disc"].Versions))
	assert.Equal(t, cfg, readFile(t, file), "floating discover config is unchanged")

	// Second run is a no-op.
	_, stderr, err = run(t, "update", "--config", file)
	require.NoError(t, err, stderr)
	assert.Contains(t, stderr, "up to date")
	beforeLock := readFile(t, filepath.Join(dir, lock.FileName))

	// Failing upgrade restores the lock.
	mu.Lock()
	releasesJSON = `[{"tag_name": "v1.1.0", "assets": [{"name": "crds.yaml"}]}, {"tag_name": "v1.0.0", "assets": [{"name": "crds.yaml"}]}]`
	failDownload = true
	mu.Unlock()
	_, _, err = run(t, "update", "--config", file)
	require.ErrorContains(t, err, "disc")
	assert.Equal(t, beforeLock, readFile(t, filepath.Join(dir, lock.FileName)), "failed upgrade preserves the lock")

	// Successful upgrade updates the lock and prunes old version.
	mu.Lock()
	failDownload = false
	mu.Unlock()
	_, stderr, err = run(t, "update", "--config", file)
	require.NoError(t, err, stderr)
	assert.Contains(t, stderr, "lock -> v1.1.0")
	assert.FileExists(t, filepath.Join(dir, "1.1.0", "main.libsonnet"))
	assert.NoDirExists(t, filepath.Join(dir, "1.0.0"))
	lk, err = lock.Read(dir)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"1.1.0"}, mapKeys(lk.Libraries["disc"].Versions))

	// generate --config replays from lock even if upstream lists a newer release.
	mu.Lock()
	releasesJSON = `[{"tag_name": "v1.2.0", "assets": [{"name": "crds.yaml"}]}, {"tag_name": "v1.1.0", "assets": [{"name": "crds.yaml"}]}]`
	mu.Unlock()
	require.NoError(t, os.RemoveAll(filepath.Join(dir, "1.1.0")))
	_, stderr, err = run(t, "generate", "--config", file)
	require.NoError(t, err, stderr)
	assert.FileExists(t, filepath.Join(dir, "1.1.0", "main.libsonnet"))
	assert.NoDirExists(t, filepath.Join(dir, "1.2.0"))
}
