package infer

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/libsonnet-gen/libsonnet-gen/pkg/config"
)

const crdYAML = `apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata: {name: certificates.cert-manager.io}
spec: {group: cert-manager.io}
---
apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata: {name: orders.acme.cert-manager.io}
spec: {group: acme.cert-manager.io}
`

func server(t *testing.T) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/openapi.yaml":
			_, _ = w.Write([]byte("openapi: 3.0.3\ncomponents: {schemas: {Pet: {type: object}}}\n"))
		case "/swagger.json":
			_, _ = w.Write([]byte(`{"swagger": "2.0", "definitions": {}}`))
		case "/crds.yaml", "/raw/o/r/c1/deploy/crds/crds.yaml":
			_, _ = w.Write([]byte(crdYAML))
		case "/schema.json":
			_, _ = w.Write([]byte(`{"type": "object"}`))
		case "/page.html":
			_, _ = w.Write([]byte("<!doctype html><html><body>hi</body></html>"))
		case "/repos/o/r/tags":
			_, _ = w.Write([]byte(`[{"name": "v1.1.0-rc.1", "commit": {"sha": "crc"}}, {"name": "v1.0.0", "commit": {"sha": "c1"}}]`))
		case "/repos/o/r/git/trees/c1":
			_, _ = w.Write([]byte(`{"tree": [{"path": "deploy/crds/crds.yaml", "type": "blob"}, {"path": "README.md", "type": "blob"}]}`))
		case "/repos/o/r/releases":
			_, _ = w.Write([]byte(`[{"tag_name": "v1.1.0-rc.1", "prerelease": true, "assets": [{"name": "crds.yaml"}]}, {"tag_name": "v1.0.0", "assets": [{"name": "crds.yaml"}]}]`))
		case "/dl/o/r/releases/download/v1.0.0/crds.yaml":
			_, _ = w.Write([]byte(crdYAML))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestInfer(t *testing.T) {
	srv := server(t)
	root := t.TempDir()
	cwd := filepath.Join(root, "sub")
	require.NoError(t, os.MkdirAll(filepath.Join(cwd, "charts", "app"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(cwd, "charts", "app", "Chart.yaml"), []byte("name: app"), 0o644))
	o := Options{Root: root, Cwd: cwd, GitHubAPI: srv.URL, GitHubRaw: srv.URL + "/raw", GitHubDownload: srv.URL + "/dl"}
	ctx := context.Background()

	tests := map[string]struct {
		source string
		flags  Flags
		want   Entry
	}{
		"oci chart": {
			"oci://ghcr.io/stefanprodan/charts/podinfo",
			Flags{Output: "lib/podinfo"},
			Entry{Output: "lib/podinfo", Type: "helm", Helm: &config.HelmChart{Chart: "oci://ghcr.io/stefanprodan/charts/podinfo"}},
		},
		"classic repo": {
			"cert-manager",
			Flags{Output: "l", Repo: "https://charts.jetstack.io", Version: "v1.19.1", SchemaMode: "infer", UsernameEnv: "U", PasswordEnv: "P"},
			Entry{Output: "l", Type: "helm", Helm: &config.HelmChart{Chart: "cert-manager", Repo: "https://charts.jetstack.io", Version: "v1.19.1", SchemaMode: "infer", Auth: &config.HelmAuth{UsernameEnv: "U", PasswordEnv: "P"}}},
		},
		"local chart dir": {
			"charts/app",
			Flags{Output: "l"},
			Entry{Output: "l", Type: "helm", Helm: &config.HelmChart{Chart: "sub/charts/app"}},
		},
		"github crds": {
			"https://github.com/o/r",
			Flags{Output: "l", CrdPath: "deploy/crds"},
			Entry{
				Output: "l", Type: "kubernetes", Groups: config.StringList{"cert-manager.io"},
				Discover: &config.Discover{Type: "github", Repo: "https://github.com/o/r", CrdPath: "deploy/crds"},
			},
		},
		"github assets": {
			"https://github.com/o/r",
			Flags{Output: "l", Assets: []string{"crds.yaml"}},
			Entry{
				Output: "l", Type: "kubernetes", Groups: config.StringList{"cert-manager.io"},
				Discover: &config.Discover{Type: "github", Repo: "https://github.com/o/r", Assets: config.StringList{"crds.yaml"}},
			},
		},
		"openapi 3": {
			srv.URL + "/openapi.yaml",
			Flags{Output: "l", Include: "^Pet"},
			Entry{Output: "l", Type: "openapi", Include: "^Pet", Openapi: srv.URL + "/openapi.yaml"},
		},
		"swagger": {
			srv.URL + "/swagger.json",
			Flags{Output: "l"},
			Entry{Output: "l", Type: "openapi", Openapi: srv.URL + "/swagger.json"},
		},
		"crd file": {
			srv.URL + "/crds.yaml",
			Flags{Output: "l", Description: "d"},
			Entry{Output: "l", Type: "kubernetes", Description: "d", Groups: config.StringList{"cert-manager.io"}, Crds: []string{srv.URL + "/crds.yaml"}},
		},
		"json schema": {
			srv.URL + "/schema.json",
			Flags{Output: "l", PatchDir: "patches"},
			Entry{Output: "l", Type: "jsonschema", PatchDir: "sub/patches", Schema: srv.URL + "/schema.json"},
		},
		"explicit type": {
			srv.URL + "/crds.yaml",
			Flags{Output: "l", Type: "kubernetes", Groups: []string{"example.io"}},
			Entry{Output: "l", Type: "kubernetes", Groups: config.StringList{"example.io"}, Crds: []string{srv.URL + "/crds.yaml"}},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := Infer(ctx, tt.source, tt.flags, o)
			require.NoError(t, err)
			assert.Equal(t, tt.want, *got)
		})
	}

	for name, tt := range map[string]struct {
		source string
		flags  Flags
		err    string
	}{
		"html":             {srv.URL + "/page.html", Flags{}, "pass --type"},
		"unreachable":      {srv.URL + "/missing.json", Flags{}, "pass --type"},
		"github no source": {"https://github.com/o/r", Flags{}, "--crd-path or --assets"},
		"github both":      {"https://github.com/o/r", Flags{CrdPath: "c", Assets: []string{"a.yaml"}}, "mutually exclusive"},
		"flag for type":    {srv.URL + "/openapi.yaml", Flags{SchemaMode: "infer"}, "--schema-mode does not apply to type openapi"},
		"crd-path non-git": {srv.URL + "/crds.yaml", Flags{CrdPath: "x"}, "--crd-path applies only to GitHub"},
		"assets non-git":   {srv.URL + "/crds.yaml", Flags{Assets: []string{"x.yaml"}}, "--assets applies only to GitHub"},
	} {
		_, err := Infer(ctx, tt.source, tt.flags, o)
		require.ErrorContains(t, err, tt.err, name)
	}
}

func TestCompactGroups(t *testing.T) {
	gs, err := CompactGroups([]string{"acme.cert-manager.io", "cert-manager.io", "trust-manager.io", "cert-manager.io"})
	require.NoError(t, err)
	assert.Equal(t, config.StringList{"cert-manager.io", "trust-manager.io"}, gs)
	_, err = CompactGroups(nil)
	require.ErrorContains(t, err, "--groups")
}
