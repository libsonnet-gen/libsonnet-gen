package discovery

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/mdobak/go-xerrors"

	"github.com/libsonnet-gen/libsonnet-gen/pkg/config"
)

// List returns the versions discovery would consider, newest first
// and filtered by includeVersions, without reading CRD trees or files: GitHub
// tag/release names in API order, or chart versions. It lists at most
// versionLimit (default 10) versions.
func List(ctx context.Context, cfg config.Discover, helmLister VersionLister) ([]string, error) {
	switch cfg.Type {
	case config.GeneratorGitHub:
		tg, err := NewGitHub(cfg)
		if err != nil {
			return nil, err
		}
		if len(tg.Assets) > 0 {
			return tg.ListReleases(ctx)
		}
		return tg.ListTags(ctx)
	case config.GeneratorHelm:
		g, err := NewHelm(cfg, helmLister)
		if err != nil {
			return nil, err
		}
		return g.discover(ctx)
	default:
		return nil, xerrors.Newf("unknown discover type: %s", cfg.Type)
	}
}

// ListTags returns the names of the newest VersionLimit tags matching
// IncludeVersions, in API order (newest first).
func (tg *GitHub) ListTags(ctx context.Context) ([]string, error) {
	var names []string
	next := fmt.Sprintf("%s/repos/%s/%s/tags?per_page=100", tg.APIBaseURL, tg.Owner, tg.Repo)
	for next != "" && len(names) < tg.VersionLimit {
		body, hdr, err := tg.Client.GetWithHeader(ctx, next, nil)
		if err != nil {
			return nil, xerrors.Newf("failed to list tags: %w", err)
		}
		var tags []GitTag
		if err := json.Unmarshal(body, &tags); err != nil {
			return nil, xerrors.Newf("failed to parse tags response: %w", err)
		}
		for _, gt := range tags {
			if len(names) < tg.VersionLimit && tg.IncludeVersions.MatchString(gt.Name) {
				names = append(names, gt.Name)
			}
		}
		next = nextPageURL(hdr.Get("Link"))
	}
	return names, nil
}

// ListReleases returns the tag names of the newest VersionLimit non-draft
// releases matching IncludeVersions that contain all configured Assets.
func (tg *GitHub) ListReleases(ctx context.Context) ([]string, error) {
	specs, err := tg.collectReleaseTargets(ctx)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(specs))
	for _, s := range specs {
		names = append(names, s.Pin.Version)
	}
	return names, nil
}
