package discovery

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mdobak/go-xerrors"
	"github.com/samber/lo"

	"github.com/libsonnet-gen/libsonnet-gen/pkg/config"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/source/fetch"
)

// Series is a line of releases in a GitHub repository: the tags (or release
// branches) made of Prefix, an optional "v" and a version.
type Series struct {
	Owner, Repo string
	// Prefix is what comes before the version, without a "v":
	// "release-" for release-1.35, empty for v1.2.3.
	Prefix string
}

// Name returns <owner>/<repo>, followed by the pattern of the refs if they
// have a prefix.
func (s Series) Name() string {
	name := s.Owner + "/" + s.Repo
	if s.Prefix != "" {
		name += " " + s.Prefix + "*"
	}
	return name
}

// Release is the newest version of a series that a library reads.
type Release struct {
	Series  Series
	Version string
}

// versionSegment splits a path segment that ends in a version into prefix and
// version. Prereleases (1.2.3-rc.1) are not versions; 8.2.0-2.1.1 is.
var versionSegment = regexp.MustCompile(`^((?:.*?[^A-Za-z0-9.])??)v?(\d+(?:\.\d+)+(?:-\d+(?:\.\d+)+)*)$`)

// TargetReleases returns the GitHub releases in one target, one per series
// with its newest version, ordered by series.
func TargetReleases(t *config.Target) []Release {
	newest := map[Series]string{}
	for _, u := range slices.Concat(t.Crds, t.Openapi, []string{t.Schema}) {
		r, ok := parseRelease(u)
		if !ok {
			continue
		}
		if v, seen := newest[r.Series]; !seen || CompareVersions(r.Version, v) > 0 {
			newest[r.Series] = r.Version
		}
	}
	releases := make([]Release, 0, len(newest))
	for s, v := range newest {
		releases = append(releases, Release{Series: s, Version: v})
	}
	slices.SortFunc(releases, func(a, b Release) int { return cmp.Compare(a.Series.Name(), b.Series.Name()) })
	return releases
}

// Releases returns the GitHub releases that the URLs in cfg.Specs point at,
// one per series with its newest version, ordered by series. URLs outside
// GitHub or without a version in their ref are ignored.
func Releases(cfg *config.Config) []Release {
	newest := map[Series]string{}
	for i := range cfg.Specs {
		for _, r := range TargetReleases(&cfg.Specs[i]) {
			if v, seen := newest[r.Series]; !seen || CompareVersions(r.Version, v) > 0 {
				newest[r.Series] = r.Version
			}
		}
	}
	releases := make([]Release, 0, len(newest))
	for s, v := range newest {
		releases = append(releases, Release{Series: s, Version: v})
	}
	slices.SortFunc(releases, func(a, b Release) int { return cmp.Compare(a.Series.Name(), b.Series.Name()) })
	return releases
}

// ReleaseFromURL reads the repository and version from a GitHub file,
// release asset, or doc.crds.dev URL.
func ReleaseFromURL(uri string) (Release, bool) {
	return parseRelease(uri)
}

// parseRelease reads repository and version from the URL of a file in a
// GitHub repository, of a release asset, or of doc.crds.dev.
func parseRelease(uri string) (Release, bool) {
	u, err := url.Parse(uri)
	if err != nil {
		return Release{}, false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	switch u.Host {
	case "raw.githubusercontent.com":
		// <owner>/<repo>/<ref>/<path>
	case "github.com":
		// <owner>/<repo>/raw/<ref>/<path>, <owner>/<repo>/releases/download/<tag>/<asset>
		switch {
		case len(parts) > 3 && parts[2] == "raw":
			parts = slices.Delete(parts, 2, 3)
		case len(parts) > 4 && parts[2] == "releases" && parts[3] == "download":
			parts = slices.Delete(parts, 2, 4)
		default:
			return Release{}, false
		}
	case "doc.crds.dev":
		// raw/github.com/<owner>/<repo>@<tag>
		if len(parts) != 4 || parts[0] != "raw" || parts[1] != "github.com" {
			return Release{}, false
		}
		repo, tag, _ := strings.Cut(parts[3], "@")
		parts = []string{parts[2], repo, tag, ""}
	default:
		return Release{}, false
	}
	if len(parts) < 4 {
		return Release{}, false
	}
	owner, repo, ref := parts[0], parts[1], parts[2:len(parts)-1]
	if len(ref) > 2 && ref[0] == "refs" && (ref[1] == "tags" || ref[1] == "heads") {
		ref = ref[2:]
	}
	// a ref may contain slashes: it ends at the first segment with a version
	for i, segment := range ref {
		if m := versionSegment.FindStringSubmatch(segment); m != nil {
			prefix := strings.Join(append(slices.Clone(ref[:i]), m[1]), "/")
			return Release{Series: Series{Owner: owner, Repo: repo, Prefix: prefix}, Version: m[2]}, true
		}
	}
	return Release{}, false
}

// RewriteRelease replaces the tag or branch in a GitHub file, release asset
// or doc.crds.dev URL with newRef, preserving the rest of the URL.
func RewriteRelease(uri, newRef string) (string, bool) {
	if _, ok := parseRelease(uri); !ok {
		return uri, false
	}
	u, err := url.Parse(uri)
	if err != nil {
		return uri, false
	}
	parts := rewriteReleaseParts(u.Host, strings.Split(strings.Trim(u.Path, "/"), "/"), newRef)
	u.Path = "/" + strings.Join(parts, "/")
	u.RawPath = ""
	return u.String(), true
}

func rewriteReleaseParts(host string, parts []string, newRef string) []string {
	if host == "doc.crds.dev" {
		repo, _, _ := strings.Cut(parts[3], "@")
		parts[3] = repo + "@" + newRef
		return parts
	}
	start := 2 // raw.githubusercontent.com/<owner>/<repo>/<ref>/...
	if host == "github.com" {
		start = 3 // /raw/<ref>/...
	}
	if host == "github.com" && parts[2] == "releases" {
		start = 4 // /releases/download/<tag>/...
	}
	refStart := start
	if len(parts) > start+1 && parts[start] == "refs" && (parts[start+1] == "tags" || parts[start+1] == "heads") {
		refStart += 2
	}
	for i := refStart; i < len(parts)-1; i++ {
		if !versionSegment.MatchString(parts[i]) {
			continue
		}
		out := slices.Clone(parts[:refStart])
		out = append(out, strings.Split(newRef, "/")...)
		return append(out, parts[i+1:]...)
	}
	return parts
}

// CompareVersions compares the versions of a series number by number.
func CompareVersions(a, b string) int {
	return slices.Compare(versionNumbers(a), versionNumbers(b))
}

func versionNumbers(v string) []uint64 {
	fields := strings.FieldsFunc(v, func(r rune) bool { return r == '.' || r == '-' })
	numbers := make([]uint64, len(fields))
	for i, f := range fields {
		numbers[i], _ = strconv.ParseUint(f, 10, 64)
	}
	return numbers
}

// VersionDepth is the number of numeric components in v.
func VersionDepth(v string) int {
	return len(versionNumbers(v))
}

// SameMinor reports whether two versions have the same major and minor
// components. Versions with fewer than two components must be identical.
func SameMinor(a, b string) bool {
	na, nb := versionNumbers(a), versionNumbers(b)
	if len(na) < 2 || len(nb) < 2 {
		return CompareVersions(a, b) == 0
	}
	return na[0] == nb[0] && na[1] == nb[1]
}

// VersionRef pairs a numeric version with the exact upstream tag or branch.
type VersionRef struct {
	Version string
	Ref     string
}

// ReleaseLister finds the newest versions of series.
type ReleaseLister struct {
	APIBaseURL string
	Client     *fetch.Client
}

// NewReleaseLister returns a lister for github.com.
func NewReleaseLister() *ReleaseLister {
	return &ReleaseLister{APIBaseURL: "https://api.github.com", Client: fetch.Default()}
}

// ListRefs returns every version and exact ref in the series of r, newest
// first. Tags are preferred; branches are used only when no tag matches.
func (l *ReleaseLister) ListRefs(ctx context.Context, r Release) ([]VersionRef, error) {
	for _, kind := range []string{"tags", "heads"} {
		refs, err := l.refs(ctx, r.Series, kind)
		if err != nil {
			return nil, err
		}
		var versions []VersionRef
		for _, ref := range refs {
			rest, ok := strings.CutPrefix(ref, r.Series.Prefix)
			if !ok {
				continue
			}
			m := versionSegment.FindStringSubmatch(rest)
			if len(m) == 0 || m[1] != "" || len(versionNumbers(m[2])) != len(versionNumbers(r.Version)) {
				continue
			}
			versions = append(versions, VersionRef{Version: m[2], Ref: ref})
		}
		slices.SortFunc(versions, func(a, b VersionRef) int {
			if c := CompareVersions(b.Version, a.Version); c != 0 {
				return c
			}
			return strings.Compare(a.Ref, b.Ref)
		})
		if len(versions) > 0 {
			return versions, nil
		}
	}
	return nil, nil
}

// List returns every version in the series of r, newest first.
func (l *ReleaseLister) List(ctx context.Context, r Release) ([]string, error) {
	refs, err := l.ListRefs(ctx, r)
	if err != nil {
		return nil, err
	}
	return lo.Map(refs, func(v VersionRef, _ int) string { return v.Version }), nil
}

// Latest returns the newest version in the series of r. It returns "" when
// the repository has no such ref.
func (l *ReleaseLister) Latest(ctx context.Context, r Release) (string, error) {
	versions, err := l.List(ctx, r)
	if err != nil || len(versions) == 0 {
		return "", err
	}
	return versions[0], nil
}

// refs lists the names of the tags or heads that may belong to s.
func (l *ReleaseLister) refs(ctx context.Context, s Series, kind string) ([]string, error) {
	var names []string
	path := strings.TrimSuffix(kind+"/"+s.Prefix, "/")
	next := fmt.Sprintf("%s/repos/%s/%s/git/matching-refs/%s?per_page=100", l.APIBaseURL, s.Owner, s.Repo, (&url.URL{Path: path}).EscapedPath())
	for next != "" {
		body, hdr, err := l.Client.GetWithHeader(ctx, next, nil)
		if err != nil {
			return nil, xerrors.Newf("failed to list %s: %w", kind, err)
		}
		var refs []struct {
			Ref string `json:"ref"`
		}
		if err := json.Unmarshal(body, &refs); err != nil {
			return nil, xerrors.Newf("failed to parse %s response: %w", kind, err)
		}
		for _, r := range refs {
			names = append(names, strings.TrimPrefix(r.Ref, "refs/"+kind+"/"))
		}
		next = nextPageURL(hdr.Get("Link"))
	}
	return names, nil
}
