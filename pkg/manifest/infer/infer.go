// Package infer builds a manifest entry from a source and flags, for
// `libsonnet-gen add`: it works out the library type (Helm chart, GitHub CRDs,
// OpenAPI document, CRD file or JSON Schema), fetching at most one probe
// document, and derives Kubernetes API groups from the CRDs.
package infer

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mdobak/go-xerrors"

	"github.com/libsonnet-gen/libsonnet-gen/pkg/config"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/discovery"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/schema"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/schema/crd"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/source/fetch"
)

// Flags are the entry settings given on the command line. Flag names equal
// the entry keys they set.
type Flags struct {
	Type, Output, Description, PatchDir, ExtensionDir string
	// kubernetes
	Groups  []string
	CrdPath string
	Assets  []string
	// openapi
	Include string
	// helm
	Repo, Version, SchemaMode, UsernameEnv, PasswordEnv string
}

// Entry is a manifest entry, in the key order it is written.
type Entry struct {
	Output       string            `json:"output"`
	Type         string            `json:"type"`
	Description  string            `json:"description,omitempty"`
	Groups       config.StringList `json:"groups,omitempty"`
	Include      string            `json:"include,omitempty"`
	PatchDir     string            `json:"patchDir,omitempty"`
	ExtensionDir string            `json:"extensionDir,omitempty"`
	Crds         []string          `json:"crds,omitempty"`
	Openapi      string            `json:"openapi,omitempty"`
	Schema       string            `json:"schema,omitempty"`
	Helm         *config.HelmChart `json:"helm,omitempty"`
	Discover     *config.Discover  `json:"discover,omitempty"`
}

// Options of Infer.
type Options struct {
	// Root is the project root; Cwd resolves relative sources and paths.
	Root, Cwd string
	// GitHubAPI, GitHubRaw and GitHubDownload override GitHub endpoints (tests).
	GitHubAPI, GitHubRaw, GitHubDownload string
}

// Infer returns the entry for source.
func Infer(ctx context.Context, source string, f Flags, o Options) (*Entry, error) {
	typ := f.Type
	var probe []byte
	if typ == "" {
		var err error
		if typ, probe, err = detect(ctx, source, f, o); err != nil {
			return nil, err
		}
	}
	if err := checkFlags(typ, source, f); err != nil {
		return nil, err
	}

	e := &Entry{
		Output: f.Output, Type: typ, Description: f.Description,
		PatchDir: rel(f.PatchDir, o), ExtensionDir: rel(f.ExtensionDir, o),
	}
	switch typ {
	case config.TypeHelm:
		h := &config.HelmChart{Chart: source, Repo: f.Repo, Version: f.Version, SchemaMode: f.SchemaMode}
		if h.Repo == "" && !fetch.IsURL(source) {
			h.Chart = rel(source, o)
		}
		if f.UsernameEnv != "" || f.PasswordEnv != "" {
			h.Auth = &config.HelmAuth{UsernameEnv: f.UsernameEnv, PasswordEnv: f.PasswordEnv}
		}
		e.Helm = h
	case config.TypeKubernetes:
		if err := kubernetes(ctx, e, source, f, o, probe); err != nil {
			return nil, err
		}
	case config.TypeOpenAPI:
		e.Openapi, e.Include = location(source, o), f.Include
	case config.TypeJSONSchema:
		e.Schema = location(source, o)
	default:
		return nil, xerrors.Messagef("type %q is invalid, must be one of kubernetes, jsonschema, openapi, helm", typ)
	}
	return e, nil
}

// kubernetes fills a kubernetes entry: a GitHub discover block or a CRD
// file, with API groups derived from the CRDs unless given.
func kubernetes(ctx context.Context, e *Entry, source string, f Flags, o Options, probe []byte) error {
	e.Groups = config.StringList(f.Groups)
	if isGitHub(source) {
		return kubernetesGitHub(ctx, e, source, f, o)
	}
	e.Crds = []string{location(source, o)}
	if len(e.Groups) > 0 {
		return nil
	}
	if probe == nil {
		var err error
		if probe, err = fetch.Get(ctx, resolve(source, o)); err != nil {
			return err
		}
	}
	gs, err := groupsOf(probe)
	if err != nil {
		return xerrors.Newf("%s: %w", source, err)
	}
	e.Groups = gs
	return nil
}

func kubernetesGitHub(ctx context.Context, e *Entry, source string, f Flags, o Options) error {
	if f.CrdPath == "" && len(f.Assets) == 0 {
		return xerrors.Message("a GitHub repository needs --crd-path or --assets")
	}
	if f.CrdPath != "" && len(f.Assets) > 0 {
		return xerrors.Message("--crd-path and --assets are mutually exclusive")
	}
	e.Discover = &config.Discover{
		Type: config.GeneratorGitHub, Repo: source, CrdPath: f.CrdPath, Assets: config.StringList(f.Assets),
	}
	if len(e.Groups) > 0 {
		return nil
	}
	gs, err := githubGroups(ctx, source, f.CrdPath, f.Assets, o)
	if err != nil {
		return err
	}
	e.Groups = gs
	return nil
}

// detect infers the type of source, returning the probe document it read.
func detect(ctx context.Context, source string, f Flags, o Options) (string, []byte, error) {
	switch {
	case strings.HasPrefix(source, "oci://"), f.Repo != "":
		return config.TypeHelm, nil, nil
	case strings.HasSuffix(source, ".tgz"), isChartDir(resolve(source, o)):
		return config.TypeHelm, nil, nil
	case isGitHub(source):
		return config.TypeKubernetes, nil, nil
	}
	data, err := fetch.Get(ctx, resolve(source, o))
	if err != nil {
		return "", nil, xerrors.Newf("cannot read %s to infer its type (pass --type): %w", source, err)
	}
	if groups, err := crd.Groups(data); err == nil && len(groups) > 0 {
		return config.TypeKubernetes, data, nil
	}
	v, err := schema.Unmarshal(data)
	doc, ok := v.(map[string]any)
	if err != nil || !ok {
		return "", nil, xerrors.Messagef("cannot infer the type of %s: it is not a JSON or YAML document (pass --type)", source)
	}
	if doc["swagger"] != nil || doc["openapi"] != nil {
		return config.TypeOpenAPI, data, nil
	}
	return config.TypeJSONSchema, data, nil
}

// checkFlags rejects flags that do not apply to typ.
func checkFlags(typ, source string, f Flags) error {
	for _, c := range []struct {
		flag  string
		set   bool
		types []string
	}{
		{"--groups", len(f.Groups) > 0, []string{config.TypeKubernetes}},
		{"--crd-path", f.CrdPath != "", []string{config.TypeKubernetes}},
		{"--assets", len(f.Assets) > 0, []string{config.TypeKubernetes}},
		{"--include", f.Include != "", []string{config.TypeOpenAPI}},
		{"--repo", f.Repo != "", []string{config.TypeHelm}},
		{"--version", f.Version != "", []string{config.TypeHelm}},
		{"--schema-mode", f.SchemaMode != "", []string{config.TypeHelm}},
		{"--username-env", f.UsernameEnv != "", []string{config.TypeHelm}},
		{"--password-env", f.PasswordEnv != "", []string{config.TypeHelm}},
	} {
		if c.set && !slices.Contains(c.types, typ) {
			return xerrors.Messagef("%s does not apply to type %s (from %s)", c.flag, typ, source)
		}
	}
	if f.CrdPath != "" && !isGitHub(source) {
		return xerrors.Message("--crd-path applies only to GitHub repositories")
	}
	if len(f.Assets) > 0 && !isGitHub(source) {
		return xerrors.Message("--assets applies only to GitHub repositories")
	}
	return nil
}

func isGitHub(source string) bool {
	_, _, err := config.ParseGitHubRepo(source)
	return err == nil && strings.Contains(source, "github.com/")
}

func isChartDir(p string) bool {
	st, err := os.Stat(filepath.Join(p, "Chart.yaml"))
	return err == nil && !st.IsDir()
}

// resolve returns source as a URL or an absolute local path.
func resolve(source string, o Options) string {
	return fetch.ResolvePath(o.Cwd, source)
}

// rel returns a local path relative to the project root, with '/'.
func rel(p string, o Options) string {
	if p == "" || fetch.IsURL(p) {
		return p
	}
	r, err := filepath.Rel(o.Root, fetch.ResolvePath(o.Cwd, p))
	if err != nil {
		return p
	}
	return filepath.ToSlash(r)
}

// location is a URL as given, or a local path relative to the root.
func location(source string, o Options) string { return rel(source, o) }

// groupsOf derives compacted API groups from the CRDs in data.
func groupsOf(data []byte) (config.StringList, error) {
	groups, err := crd.Groups(data)
	if err != nil {
		return nil, err
	}
	return CompactGroups(groups)
}

// CompactGroups sorts and deduplicates API group domains, dropping any
// subdomain (such as acme.cert-manager.io) covered by a parent domain
// (cert-manager.io) already present.
func CompactGroups(groups []string) (config.StringList, error) {
	if len(groups) == 0 {
		return nil, xerrors.Message("no CustomResourceDefinitions found to derive groups from (pass --groups)")
	}
	sorted := slices.Clone(groups)
	slices.Sort(sorted)
	sorted = slices.Compact(sorted)

	// Sort shortest label count first so parent domains are kept before children.
	slices.SortFunc(sorted, func(a, b string) int {
		na, nb := strings.Count(a, "."), strings.Count(b, ".")
		if na != nb {
			return na - nb
		}
		return strings.Compare(a, b)
	})
	var kept []string
	for _, g := range sorted {
		covered := false
		for _, parent := range kept {
			if strings.HasSuffix(g, "."+parent) {
				covered = true
				break
			}
		}
		if !covered {
			kept = append(kept, g)
		}
	}
	slices.Sort(kept)
	return config.StringList(kept), nil
}

// githubGroups reads the CRDs of the newest matching version.
func githubGroups(ctx context.Context, repo, crdPath string, assets []string, o Options) (config.StringList, error) {
	limit, dedupe := 1, false
	cfg := config.Discover{
		Type: config.GeneratorGitHub, Repo: repo, CrdPath: crdPath, Assets: config.StringList(assets),
		VersionLimit: &limit, DedupeCrds: &dedupe,
		IncludeVersions: config.DefaultIncludeVersions,
	}
	tg, err := discovery.NewGitHub(cfg)
	if err != nil {
		return nil, err
	}
	if o.GitHubAPI != "" {
		tg.APIBaseURL = o.GitHubAPI
	}
	if o.GitHubRaw != "" {
		tg.RawBaseURL = o.GitHubRaw
	}
	if o.GitHubDownload != "" {
		tg.DownloadBaseURL = o.GitHubDownload
	}
	targets, err := tg.Targets(ctx)
	if err != nil {
		return nil, xerrors.Newf("cannot find CRDs to derive groups (pass --groups or check --crd-path/--assets): %w", err)
	}
	var groups []string
	for _, u := range targets[0].Crds {
		data, err := fetch.Get(ctx, u)
		if err != nil {
			return nil, err
		}
		g, err := crd.Groups(data)
		if err != nil {
			return nil, xerrors.Newf("%s: %w", u, err)
		}
		groups = append(groups, g...)
	}
	return CompactGroups(groups)
}
