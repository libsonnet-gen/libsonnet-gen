package install

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/libsonnet-gen/libsonnet-gen/pkg/config"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/discovery"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/source/fetch"
)

func TestPlanLibraryUpdate(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/repos/cert-manager/cert-manager/git/matching-refs/tags":
			fmt.Fprint(w, `[
				{"ref":"refs/tags/v1.20.0"},
				{"ref":"refs/tags/v1.19.2"},
				{"ref":"refs/tags/v1.19.1"},
				{"ref":"refs/tags/v1.18.4"},
				{"ref":"refs/tags/v1.18.3"}
			]`)
		case "/repos/cert-manager/cert-manager/releases/tags/v1.20.0",
			"/repos/cert-manager/cert-manager/releases/tags/v1.19.2",
			"/repos/cert-manager/cert-manager/releases/tags/v1.18.4":
			fmt.Fprint(w, `{"assets":[]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	lister := &discovery.ReleaseLister{APIBaseURL: server.URL, Client: fetch.Default()}

	data := []byte(`{
  "description": "cert-manager jsonnet library",
  "prefix": "^io\\.cert-manager\\..*",
  "specs": [
    {
      "output": "1.19.1",
      "crds": ["https://github.com/cert-manager/cert-manager/releases/download/v1.19.1/cert-manager.crds.yaml"]
    },
    {
      "output": "1.18.3",
      "crds": ["https://github.com/cert-manager/cert-manager/releases/download/v1.18.3/cert-manager.crds.yaml"]
    }
  ]
}
`)
	dir := t.TempDir()
	file := filepath.Join(dir, "cert-manager.libsonnet-gen.json")
	require.NoError(t, os.WriteFile(file, data, 0o644))
	cfg, err := config.Load(file)
	require.NoError(t, err)

	update, err := PlanLibraryUpdate(t.Context(), file, data, cfg, lister)
	require.NoError(t, err)
	require.NotNil(t, update)
	assert.Equal(t, int32(4), requests.Load(), "one series listing and one asset check per changed target")
	assert.Contains(t, string(update.Data), `"description": "cert-manager jsonnet library"`)
	assert.Contains(t, string(update.Data), `"prefix": "^io\\.cert-manager\\..*"`)
	assert.NotContains(t, string(update.Data), "1.19.1")
	assert.NotContains(t, string(update.Data), "1.18.3")
	assert.Equal(t, []string{"1.20.0", "1.19.2", "1.18.4"}, targetOutputs(update.Config))
	assert.Equal(t, []string{
		"cert-manager/cert-manager: 1.19.1 -> 1.19.2",
		"cert-manager/cert-manager: 1.18.3 -> 1.18.4",
		"cert-manager/cert-manager: 1.19.1 -> 1.20.0 (new target)",
	}, update.Changes)

	updated, err := config.Parse(update.Data)
	require.NoError(t, err)
	assert.Equal(t, "https://github.com/cert-manager/cert-manager/releases/download/v1.20.0/cert-manager.crds.yaml", updated.Specs[0].Crds[0])

	upToDate, err := PlanLibraryUpdate(t.Context(), file, update.Data, updated, lister)
	require.NoError(t, err)
	assert.Nil(t, upToDate)
}

func TestPlanLibraryUpdateReleaseBranch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/kubernetes/kubernetes/git/matching-refs/tags/release-":
			fmt.Fprint(w, `[]`)
		case "/repos/kubernetes/kubernetes/git/matching-refs/heads/release-":
			fmt.Fprint(w, `[{"ref":"refs/heads/release-1.36"},{"ref":"refs/heads/release-1.35"}]`)
		case "/repos/kubernetes/kubernetes/git/trees/release-1.36":
			fmt.Fprint(w, `{"tree":[]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	lister := &discovery.ReleaseLister{APIBaseURL: server.URL, Client: fetch.Default()}
	data := []byte(`{"specs":[{"output":"1.35","crds":["https://raw.githubusercontent.com/kubernetes/kubernetes/release-1.35/api/openapi-spec/v3"]}]}`)
	cfg, err := config.Parse(data)
	require.NoError(t, err)
	cfg.LibName = "k8s"
	update, err := PlanLibraryUpdate(t.Context(), "k8s.libsonnet-gen.json", data, cfg, lister)
	require.NoError(t, err)
	require.NotNil(t, update)
	assert.Equal(t, []string{"1.36", "1.35"}, targetOutputs(update.Config))
	assert.Contains(t, string(update.Data), "release-1.36/api/openapi-spec/v3")
}

func targetOutputs(cfg *config.Config) []string {
	outputs := make([]string, len(cfg.Specs))
	for i, target := range cfg.Specs {
		outputs[i] = target.Output
	}
	return outputs
}
