package discovery

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/mdobak/go-xerrors"

	"github.com/libsonnet-gen/libsonnet-gen/pkg/config"
)

type sourceKey struct {
	kind, owner, repo, ref string
}

type sourceGroup struct {
	files map[string]bool
	dirs  map[string]bool
}

// Unlisted returns source documents available upstream at a target's refs but
// not listed in the target. Release assets are compared by name; raw files are
// compared with other JSON/YAML files in the same directories. The check is
// best-effort: unsupported URL forms are ignored.
func (l *ReleaseLister) Unlisted(ctx context.Context, t *config.Target) ([]string, error) {
	groups := map[sourceKey]*sourceGroup{}
	for _, uri := range slices.Concat(t.Crds, t.Openapi, []string{t.Schema}) {
		g, file, ok := sourceFile(uri)
		if !ok {
			continue
		}
		if groups[*g] == nil {
			groups[*g] = &sourceGroup{files: map[string]bool{}, dirs: map[string]bool{}}
		}
		group := groups[*g]
		group.files[file] = true
		group.dirs[path.Dir(file)] = true
	}

	var unlisted []string
	var errs error
	for key, group := range groups {
		available, err := l.sourceFiles(ctx, key)
		if err != nil {
			errs = xerrors.Append(errs, err)
			continue
		}
		for _, file := range available {
			if !sourceDocument(file) || group.files[file] || !group.dirs[path.Dir(file)] {
				continue
			}
			unlisted = append(unlisted, fmt.Sprintf("%s/%s@%s: %s", key.owner, key.repo, key.ref, file))
		}
	}
	slices.Sort(unlisted)
	return slices.Compact(unlisted), errs
}

func sourceFile(uri string) (*sourceKey, string, bool) {
	if _, ok := ReleaseFromURL(uri); !ok {
		return nil, "", false
	}
	u, err := url.Parse(uri)
	if err != nil {
		return nil, "", false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	g := &sourceKey{}
	start := 0
	switch {
	case u.Host == "github.com" && len(parts) > 5 && parts[2] == "releases" && parts[3] == "download":
		g.kind, start = "release", 4
	case u.Host == "github.com" && len(parts) > 4 && parts[2] == "raw":
		g.kind, start = "tree", 3
	case u.Host == "raw.githubusercontent.com":
		g.kind, start = "tree", 2
	default:
		return nil, "", false
	}
	g.owner, g.repo = parts[0], parts[1]
	for i := start; i < len(parts)-1; i++ {
		if !versionSegment.MatchString(parts[i]) {
			continue
		}
		g.ref = strings.Join(parts[start:i+1], "/")
		return g, strings.Join(parts[i+1:], "/"), true
	}
	return nil, "", false
}

func (l *ReleaseLister) sourceFiles(ctx context.Context, g sourceKey) ([]string, error) {
	switch g.kind {
	case "release":
		endpoint := fmt.Sprintf("%s/repos/%s/%s/releases/tags/%s", l.APIBaseURL, g.owner, g.repo, (&url.URL{Path: g.ref}).EscapedPath())
		body, _, err := l.Client.GetWithHeader(ctx, endpoint, nil)
		if err != nil {
			return nil, xerrors.Newf("list release assets for %s/%s@%s: %w", g.owner, g.repo, g.ref, err)
		}
		var release struct {
			Assets []struct {
				Name string `json:"name"`
			} `json:"assets"`
		}
		if err := json.Unmarshal(body, &release); err != nil {
			return nil, xerrors.Newf("parse release assets for %s/%s@%s: %w", g.owner, g.repo, g.ref, err)
		}
		var files []string
		for _, asset := range release.Assets {
			files = append(files, asset.Name)
		}
		return files, nil
	case "tree":
		endpoint := fmt.Sprintf("%s/repos/%s/%s/git/trees/%s?recursive=1", l.APIBaseURL, g.owner, g.repo, (&url.URL{Path: g.ref}).EscapedPath())
		body, _, err := l.Client.GetWithHeader(ctx, endpoint, nil)
		if err != nil {
			return nil, xerrors.Newf("list source files for %s/%s@%s: %w", g.owner, g.repo, g.ref, err)
		}
		var tree struct {
			Tree []struct {
				Path string `json:"path"`
				Type string `json:"type"`
			} `json:"tree"`
		}
		if err := json.Unmarshal(body, &tree); err != nil {
			return nil, xerrors.Newf("parse source files for %s/%s@%s: %w", g.owner, g.repo, g.ref, err)
		}
		var files []string
		for _, entry := range tree.Tree {
			if entry.Type == "blob" {
				files = append(files, entry.Path)
			}
		}
		return files, nil
	default:
		return nil, nil
	}
}

func sourceDocument(file string) bool {
	switch strings.ToLower(path.Ext(file)) {
	case ".json", ".yaml", ".yml":
		return true
	default:
		return false
	}
}
