package discovery

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/libsonnet-gen/libsonnet-gen/pkg/config"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/source/fetch"
)

func TestParseRelease(t *testing.T) {
	release := func(repo, prefix, version string) *Release {
		return &Release{Series: Series{Owner: "o", Repo: repo, Prefix: prefix}, Version: version}
	}
	for uri, want := range map[string]*Release{
		"https://raw.githubusercontent.com/o/r/v1.2.3/config/crd.yaml":                       release("r", "", "1.2.3"),
		"https://raw.githubusercontent.com/o/r/1.28.3/files/crd.yaml":                        release("r", "", "1.28.3"),
		"https://raw.githubusercontent.com/o/r/refs/tags/v0.8.4/helm/crds//x.yaml":           release("r", "", "0.8.4"),
		"https://raw.githubusercontent.com/o/r/refs/heads/release-1.35/api/swagger.json":     release("r", "release-", "1.35"),
		"https://raw.githubusercontent.com/o/r/release-1.35/api/swagger.json":                release("r", "release-", "1.35"),
		"https://raw.githubusercontent.com/o/r/chart/vault-operator/1.17.0/charts/crd.yaml":  release("r", "chart/vault-operator/", "1.17.0"),
		"https://raw.githubusercontent.com/o/r/vertical-pod-autoscaler-1.0.0/deploy/crd.yml": release("r", "vertical-pod-autoscaler-", "1.0.0"),
		"https://raw.githubusercontent.com/o/r/8.2.0-2.1.1/helm/crd.yaml":                    release("r", "", "8.2.0-2.1.1"),
		"https://github.com/o/r/raw/v1.14.0/charts/crd.yaml":                                 release("r", "", "1.14.0"),
		"https://github.com/o/r/releases/download/v1.19.1/crds.yaml":                         release("r", "", "1.19.1"),
		"https://github.com/o/r/releases/download/knative-v1.17.0/crds.yaml":                 release("r", "knative-", "1.17.0"),
		"https://github.com/o/r/releases/download/0.50.1/strimzi-crds-0.50.1.yaml":           release("r", "", "0.50.1"),
		"https://doc.crds.dev/raw/github.com/o/r@v0.2.3":                                     release("r", "", "0.2.3"),

		"https://raw.githubusercontent.com/o/r/main/config/crd.yaml":   nil,
		"https://raw.githubusercontent.com/o/r/main/schema-1.2.3.json": nil,
		"https://raw.githubusercontent.com/o/r/v1.2.3-rc.1/crd.yaml":   nil,
		"https://github.com/o/r/releases/latest/download/crds.yaml":    nil,
		"https://github.com/o/r":                                             nil,
		"https://doc.crds.dev/raw/github.com/o/r":                            nil,
		"https://doc.crds.dev/github.com/o/r@v0.2.3":                         nil,
		"https://app.getambassador.io/yaml/emissary/3.9.1/crds.yaml":         nil,
		"https://example.com/raw.githubusercontent.com/o/r/v1.2.3/crds.yaml": nil,
		"crds/1.9/crds.yaml":                                                 nil,
		"":                                                                   nil,
	} {
		got, ok := parseRelease(uri)
		if want == nil {
			assert.False(t, ok, "%s: %+v", uri, got)
			continue
		}
		assert.True(t, ok, uri)
		assert.Equal(t, *want, got, uri)
	}
}

func TestRewriteRelease(t *testing.T) {
	for _, tt := range []struct{ name, uri, version, want string }{
		{"raw", "https://raw.githubusercontent.com/o/r/v1.2.3/config/crd.yaml", "v1.2.4", "https://raw.githubusercontent.com/o/r/v1.2.4/config/crd.yaml"},
		{"tag ref", "https://raw.githubusercontent.com/o/r/refs/tags/v0.8.4/helm/crds/x.yaml", "v0.8.5", "https://raw.githubusercontent.com/o/r/refs/tags/v0.8.5/helm/crds/x.yaml"},
		{"branch ref", "https://raw.githubusercontent.com/o/r/refs/heads/release-1.35/api/swagger.json", "release-1.36", "https://raw.githubusercontent.com/o/r/refs/heads/release-1.36/api/swagger.json"},
		{"github raw", "https://github.com/o/r/raw/v1.14.0/charts/crd.yaml", "v1.14.1", "https://github.com/o/r/raw/v1.14.1/charts/crd.yaml"},
		{"release asset", "https://github.com/o/r/releases/download/v1.19.1/crds.yaml", "v1.19.2", "https://github.com/o/r/releases/download/v1.19.2/crds.yaml"},
		{"doc crds", "https://doc.crds.dev/raw/github.com/o/r@v0.2.3", "v0.2.4", "https://doc.crds.dev/raw/github.com/o/r@v0.2.4"},
		{"mixed tag style", "https://github.com/o/r/releases/download/v1.9.0/crds.yaml", "1.10.1", "https://github.com/o/r/releases/download/1.10.1/crds.yaml"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := RewriteRelease(tt.uri, tt.version)
			assert.True(t, ok)
			assert.Equal(t, tt.want, got)
		})
	}
	got, ok := RewriteRelease("https://example.com/crds.yaml", "1.2.3")
	assert.False(t, ok)
	assert.Equal(t, "https://example.com/crds.yaml", got)
}

func TestReleases(t *testing.T) {
	raw := "https://raw.githubusercontent.com/"
	got := Releases(&config.Config{Specs: []config.Target{
		{Crds: []string{raw + "o/b/v1.9.0/a.yaml", raw + "o/b/v1.9.0/b.yaml", "local.yaml"}},
		{Crds: []string{raw + "o/b/v1.10.0/a.yaml"}},
		{Openapi: config.StringList{raw + "o/b/release-4.5/swagger.json"}},
		{Schema: raw + "o/a/2.0/schema.json"},
	}})
	assert.Equal(t, []Release{
		{Series: Series{Owner: "o", Repo: "a"}, Version: "2.0"},
		{Series: Series{Owner: "o", Repo: "b"}, Version: "1.10.0"},
		{Series: Series{Owner: "o", Repo: "b", Prefix: "release-"}, Version: "4.5"},
	}, got, "one release per series, compared by number, not as text")
	assert.Equal(t, "o/b", got[1].Series.Name())
	assert.Equal(t, "o/b release-*", got[2].Series.Name())
}

func TestReleaseLister_Latest(t *testing.T) {
	refs := map[string][]string{
		"/repos/o/r/git/matching-refs/tags": {
			"v1.9.0", "v1.10.0", "v1.11.0-rc.1", "1.10.1", "v2.0", "v20260101",
			"chart/app/9.0.0", "nightly-8.0.0",
		},
		"/repos/o/r/git/matching-refs/tags/chart/app":     {"chart/app/1.0.0", "chart/app/1.2.0", "chart/app/x-3.0.0", "chart/app2/4.0.0"},
		"/repos/o/k/git/matching-refs/heads/release-":     {"release-1.9", "release-1.35", "release-1.36.1"},
		"/repos/o/r/git/matching-refs/tags/a%20b-":        {"a b-1.1"},
		"/repos/o/paged/git/matching-refs/tags":           {"v1.0.0"},
		"/repos/o/paged/git/matching-refs/tags?next-page": {"v1.1.0"},
	}
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/repos/o/gone/") {
			http.NotFound(w, r)
			return
		}
		key := r.URL.EscapedPath()
		if strings.HasPrefix(key, "/repos/o/paged/") {
			if r.URL.Query().Get("page") == "2" {
				key += "?next-page"
			} else {
				w.Header().Set("Link", fmt.Sprintf(`<%s%s?page=2>; rel="next"`, srv.URL, key))
			}
		}
		kind := "tags"
		if strings.Contains(key, "/heads") {
			kind = "heads"
		}
		var out []string
		for _, name := range refs[key] {
			out = append(out, fmt.Sprintf(`{"ref": "refs/%s/%s"}`, kind, name))
		}
		fmt.Fprintf(w, "[%s]", strings.Join(out, ","))
	}))
	t.Cleanup(srv.Close)
	l := &ReleaseLister{APIBaseURL: srv.URL, Client: fetch.New()}

	for _, tt := range []struct{ name, repo, prefix, version, want string }{
		{"newest stable version, with or without v", "r", "", "1.9.0", "1.10.1"},
		{"only versions with as many numbers", "r", "", "1.5", "2.0"},
		{"prefix with slashes", "r", "chart/app/", "1.0.0", "1.2.0"},
		{"escaped prefix", "r", "a b-", "1.0", "1.1"},
		{"branches when no tag matches", "k", "release-", "1.9", "1.35"},
		{"all pages", "paged", "", "1.0.0", "1.1.0"},
		{"no such series", "r", "other-", "1.0.0", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := l.Latest(t.Context(), Release{Series: Series{Owner: "o", Repo: tt.repo, Prefix: tt.prefix}, Version: tt.version})
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}

	_, err := l.Latest(t.Context(), Release{Series: Series{Owner: "o", Repo: "gone"}, Version: "1.0.0"})
	require.ErrorContains(t, err, "failed to list tags")
}
