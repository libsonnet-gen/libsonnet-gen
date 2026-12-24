package install

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thisisibrahimd/libsonnet-gen/pkg/config"
	"github.com/thisisibrahimd/libsonnet-gen/pkg/discovery"
	"github.com/thisisibrahimd/libsonnet-gen/pkg/lock"
	"github.com/thisisibrahimd/libsonnet-gen/pkg/manifest"
	"github.com/thisisibrahimd/libsonnet-gen/pkg/source/fetch"
)

func TestOutdated_GitHubURLs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/a/git/matching-refs/tags":
			fmt.Fprint(w, `[{"ref": "refs/tags/v1.0.0"}, {"ref": "refs/tags/v1.2.0"}, {"ref": "refs/tags/v2.0.0-rc.1"}]`)
		case "/repos/o/b/git/matching-refs/tags":
			fmt.Fprint(w, `[{"ref": "refs/tags/v0.1.0"}]`)
		case "/repos/o/none/git/matching-refs/tags", "/repos/o/none/git/matching-refs/heads":
			fmt.Fprint(w, `[]`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	opts := OutdatedOptions{Releases: &discovery.ReleaseLister{APIBaseURL: srv.URL, Client: fetch.New()}}

	url := func(repo, version string) string {
		return "https://github.com/o/" + repo + "/releases/download/" + version + "/crds.yaml"
	}
	check := func(urls ...string) []Row {
		t.Helper()
		cfg := &config.Config{Type: config.TypeKubernetes}
		for i, u := range urls {
			cfg.Specs = append(cfg.Specs, config.Target{Output: strconv.Itoa(i), Crds: []string{u}})
		}
		return Outdated(t.Context(), t.TempDir(), &lock.Lock{}, &manifest.Library{Name: "x", Config: cfg}, opts)
	}

	assert.Equal(t, []Row{{Name: "x", Current: "1.0.0", Latest: "1.2.0", Status: StatusOutdated}}, check(url("a", "v0.9.0"), url("a", "v1.0.0")))
	assert.Equal(t, []Row{{Name: "x", Current: "1.2.0", Latest: "1.2.0", Status: StatusUpToDate}}, check(url("a", "v1.2.0"), url("a", "v1.0.0")))
	assert.Equal(t, []Row{{Name: "x", Current: "1.3.0", Latest: "1.2.0", Status: StatusUpToDate}}, check(url("a", "v1.3.0")), "a withdrawn tag is not outdated")
	assert.Equal(t, []Row{
		{Name: "x", Source: "o/a", Current: "1.0.0", Latest: "1.2.0", Status: StatusOutdated},
		{Name: "x", Source: "o/b", Current: "0.1.0", Latest: "0.1.0", Status: StatusUpToDate},
	}, check(url("b", "v0.1.0"), url("a", "v1.0.0")), "one row per repository")
	assert.Equal(t, []Row{{Name: "x", Current: "1.0.0", Status: StatusNotUpdatable}}, check(url("none", "v1.0.0")))
	assert.Equal(t, []Row{{Name: "x", Status: StatusNotUpdatable}}, check("https://example.com/1.0.0/crds.yaml", "crds.yaml"))

	rows := check(url("gone", "v1.0.0"), url("b", "v0.1.0"))
	require.Len(t, rows, 2)
	assert.Equal(t, StatusUpToDate, rows[0].Status, "a failing repository does not affect the others")
	assert.Equal(t, StatusError, rows[1].Status)
	assert.Contains(t, rows[1].Error, "404")
}
