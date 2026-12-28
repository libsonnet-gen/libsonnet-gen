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

func TestPlanLibraryUpdateMixedTagStyle(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/git/matching-refs/tags":
			fmt.Fprint(w, `[{"ref":"refs/tags/v1.9.0"},{"ref":"refs/tags/1.10.1"}]`)
		case "/repos/o/r/releases/tags/1.10.1":
			fmt.Fprint(w, `{"assets":[]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	lister := &discovery.ReleaseLister{APIBaseURL: server.URL, Client: fetch.Default()}
	data := []byte(`{"specs":[{"output":"1.9.0","crds":["https://github.com/o/r/releases/download/v1.9.0/crds.yaml"]}]}`)
	cfg, err := config.Parse(data)
	require.NoError(t, err)
	update, err := PlanLibraryUpdate(t.Context(), "app.libsonnet-gen.json", data, cfg, lister)
	require.NoError(t, err)
	require.NotNil(t, update)
	assert.Equal(t, "1.10.1", update.Config.Specs[0].Output)
	assert.Equal(t, "https://github.com/o/r/releases/download/1.10.1/crds.yaml", update.Config.Specs[0].Crds[0])
}

func TestPlanLibraryUpdateInventoryFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/o/r/git/matching-refs/tags" {
			fmt.Fprint(w, `[{"ref":"refs/tags/v1.0.1"},{"ref":"refs/tags/v1.0.0"}]`)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(server.Close)
	lister := &discovery.ReleaseLister{APIBaseURL: server.URL, Client: fetch.New()}
	data := []byte(`{"specs":[{"output":"1.0.0","crds":["https://github.com/o/r/releases/download/v1.0.0/crds.yaml"]}]}`)
	cfg, err := config.Parse(data)
	require.NoError(t, err)
	update, err := PlanLibraryUpdate(t.Context(), "app.libsonnet-gen.json", data, cfg, lister)
	require.NoError(t, err)
	require.NotNil(t, update)
	require.Len(t, update.Warnings, 1)
	assert.Contains(t, update.Warnings[0], "cannot check for unlisted upstream files")
}

func TestPlanLibraryUpdateMultiSource(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/fluxcd/source-controller/git/matching-refs/tags":
			fmt.Fprint(w, `[{"ref":"refs/tags/v1.6.3"},{"ref":"refs/tags/v1.6.2"}]`)
		case "/repos/fluxcd/kustomize-controller/git/matching-refs/tags":
			fmt.Fprint(w, `[{"ref":"refs/tags/v1.7.0"},{"ref":"refs/tags/v1.6.1"}]`)
		case "/repos/fluxcd/source-controller/releases/tags/v1.6.3",
			"/repos/fluxcd/kustomize-controller/releases/tags/v1.6.1":
			fmt.Fprint(w, `{"assets":[]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	lister := &discovery.ReleaseLister{APIBaseURL: server.URL, Client: fetch.Default()}
	data := []byte(`{"specs":[{"output":"2.6.4","crds":[
		"https://github.com/fluxcd/source-controller/releases/download/v1.6.2/source-controller.crds.yaml",
		"https://github.com/fluxcd/kustomize-controller/releases/download/v1.6.1/kustomize-controller.crds.yaml"
	]}]}`)
	cfg, err := config.Parse(data)
	require.NoError(t, err)
	update, err := PlanLibraryUpdate(t.Context(), "fluxcd.libsonnet-gen.json", data, cfg, lister)
	require.NoError(t, err)
	require.NotNil(t, update)
	require.Len(t, update.Config.Specs, 1, "no umbrella target is invented")
	assert.Equal(t, "2.6.4", update.Config.Specs[0].Output)
	assert.Equal(t, "https://github.com/fluxcd/source-controller/releases/download/v1.6.3/source-controller.crds.yaml", update.Config.Specs[0].Crds[0])
	assert.Equal(t, "https://github.com/fluxcd/kustomize-controller/releases/download/v1.6.1/kustomize-controller.crds.yaml", update.Config.Specs[0].Crds[1])
	require.Len(t, update.Warnings, 1)
	assert.Contains(t, update.Warnings[0], "requires manual output selection")
	assert.Contains(t, update.Warnings[0], "1.7.0")
}

func TestPlanLibraryUpdateTiedVariants(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/git/matching-refs/tags":
			fmt.Fprint(w, `[{"ref":"refs/tags/v1.6.0"},{"ref":"refs/tags/v1.5.2"},{"ref":"refs/tags/v1.5.1"}]`)
		case "/repos/o/r/releases/tags/v1.6.0", "/repos/o/r/releases/tags/v1.5.2":
			fmt.Fprint(w, `{"assets":[]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	lister := &discovery.ReleaseLister{APIBaseURL: server.URL, Client: fetch.Default()}
	data := []byte(`{"specs":[
		{"output":"1.5.1","crds":["https://github.com/o/r/releases/download/v1.5.1/standard.yaml"]},
		{"output":"1.5.1-experimental","crds":["https://github.com/o/r/releases/download/v1.5.1/experimental.yaml"]}
	]}`)
	cfg, err := config.Parse(data)
	require.NoError(t, err)
	update, err := PlanLibraryUpdate(t.Context(), "gateway.libsonnet-gen.json", data, cfg, lister)
	require.NoError(t, err)
	require.NotNil(t, update)
	assert.Equal(t, []string{"1.6.0", "1.6.0-experimental", "1.5.2", "1.5.2-experimental"}, targetOutputs(update.Config))
	assert.Equal(t, "https://github.com/o/r/releases/download/v1.6.0/standard.yaml", update.Config.Specs[0].Crds[0])
	assert.Equal(t, "https://github.com/o/r/releases/download/v1.6.0/experimental.yaml", update.Config.Specs[1].Crds[0])
}

func TestReplaceOutputVersion(t *testing.T) {
	for _, tt := range []struct{ name, output, current, latest, want string }{
		{"directory prefix", "provider-aws/0.36.1", "0.36.1", "0.37.0", "provider-aws/0.37.0"},
		{"patch with directory prefix", "provider-aws/0.36.1", "0.36.1", "0.36.2", "provider-aws/0.36.2"},
		{"variant suffix", "1.5.1-experimental", "1.5.1", "1.6.0", "1.6.0-experimental"},
		{"variant patch", "1.5.1-experimental", "1.5.1", "1.5.2", "1.5.2-experimental"},
		{"plain", "1.19.1", "1.19.1", "1.20.0", "1.20.0"},
		{"not a component boundary", "11.0.0", "1.0.0", "2.0.0", "11.0.0"},
		{"not a dotted boundary", "1.0.0.1", "1.0.0", "2.0.0", "1.0.0.1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, replaceOutputVersion(tt.output, tt.current, tt.latest))
		})
	}
}

func targetOutputs(cfg *config.Config) []string {
	outputs := make([]string, len(cfg.Specs))
	for i, target := range cfg.Specs {
		outputs[i] = target.Output
	}
	return outputs
}
