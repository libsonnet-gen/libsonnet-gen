package discovery

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/libsonnet-gen/libsonnet-gen/pkg/config"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/source/fetch"
)

func TestReleaseListerUnlisted(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/releases/tags/v1.2.0":
			fmt.Fprint(w, `{"assets":[{"name":"crds.yaml"},{"name":"new.yaml"},{"name":"checksums.txt"}]}`)
		case "/repos/o/r/git/trees/v1.2.0":
			fmt.Fprint(w, `{"tree":[
				{"path":"deploy/crds.yaml","type":"blob"},
				{"path":"deploy/new.yaml","type":"blob"},
				{"path":"deploy/README.md","type":"blob"},
				{"path":"other/ignored.yaml","type":"blob"}
			]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	lister := &ReleaseLister{APIBaseURL: server.URL, Client: fetch.New()}
	target := config.Target{Crds: []string{
		"https://github.com/o/r/releases/download/v1.2.0/crds.yaml",
		"https://raw.githubusercontent.com/o/r/v1.2.0/deploy/crds.yaml",
	}}
	unlisted, err := lister.Unlisted(t.Context(), &target)
	require.NoError(t, err)
	assert.Equal(t, []string{"o/r@v1.2.0: deploy/new.yaml", "o/r@v1.2.0: new.yaml"}, unlisted)
}
