// Package kubernetes compiles Kubernetes schema definitions (from OpenAPI
// documents or CRDs) into a multi-file Jsonnet library with one entry per
// group, version and kind, constructors and docsonnet documentation.
package kubernetes

import (
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/mdobak/go-xerrors"

	"github.com/libsonnet-gen/libsonnet-gen/pkg/compiler/kubernetes/model"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/compiler/kubernetes/render"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/library"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/schema/swagger"
)

var groupRe = regexp.MustCompile(`^[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+)*$`)

// Options describe the generated library.
type Options struct {
	// Groups lists API group domains (normal order, such as "cert-manager.io")
	// selecting definitions to include. Empty includes every definition.
	Groups      []string
	LibName     string
	Version     string
	Description string
}

// GroupsRegex converts normal-order API group domains into the reversed-domain
// regex expected by model.Load. An empty slice returns an empty regex matching
// every definition.
func GroupsRegex(groups []string) (string, error) {
	if len(groups) == 0 {
		return "", nil
	}
	parts := make([]string, 0, len(groups))
	for _, g := range groups {
		if !groupRe.MatchString(g) {
			return "", xerrors.Messagef("invalid group %q: must be a domain name such as \"cert-manager.io\"", g)
		}
		labels := strings.Split(g, ".")
		slices.Reverse(labels)
		parts = append(parts, regexp.QuoteMeta(strings.Join(labels, ".")))
	}
	slices.Sort(parts)
	parts = slices.Compact(parts)
	if len(parts) == 1 {
		return "^" + parts[0] + `\..*`, nil
	}
	return "^(" + strings.Join(parts, "|") + `)\..*`, nil
}

// Library compiles the definitions matching opts.Groups into the files of a
// library: gen.libsonnet and _gen/<group>/<version>/<kind>.libsonnet.
func Library(defs swagger.Definitions, opts Options) (library.Files, error) {
	pattern, err := GroupsRegex(opts.Groups)
	if err != nil {
		return nil, err
	}
	groups := model.Load(&defs, pattern)
	if len(groups) == 0 {
		return nil, xerrors.Newf("no definitions match groups %v (%d definitions loaded)", opts.Groups, len(defs))
	}

	files := library.Files{
		library.IndexFile: render.Index(groups, opts.LibName, "", opts.Version, opts.Description).String(),
	}
	for name, group := range groups {
		for fn, o := range render.Group(name, group) {
			files[path.Join(library.GenDir, name, filepath.ToSlash(fn))] = o.String()
		}
	}
	return files, nil
}
