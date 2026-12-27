package install

import (
	"context"
	"fmt"
	"slices"

	"github.com/mdobak/go-xerrors"

	"github.com/libsonnet-gen/libsonnet-gen/pkg/config"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/discovery"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/manifest"
)

// LibraryUpdate is a format-preserving edit of one standalone library file.
type LibraryUpdate struct {
	Name     string
	File     string
	Data     []byte
	Config   *config.Config
	Changes  []string
	Warnings []string
}

type targetUpdate struct {
	index         int
	target        config.Target
	addition      *config.Target
	primary       discovery.Release
	primaryLatest string
	hasPrimary    bool
	changes       []string
}

type releaseList func(discovery.Release) ([]string, error)

// PlanLibraryUpdate compares every target's GitHub URLs with upstream. Patch
// releases replace existing targets; a newer minor or major adds a target
// beside the newest current one. Nothing is written.
func PlanLibraryUpdate(ctx context.Context, file string, data []byte, cfg *config.Config, lister *discovery.ReleaseLister) (*LibraryUpdate, error) {
	if lister == nil {
		lister = discovery.NewReleaseLister()
	}
	plans, newest, err := planTargets(cfg, cachedReleaseList(ctx, lister))
	if err != nil {
		return nil, err
	}
	edited, changes, err := applyTargetUpdates(data, cfg, plans, newest)
	if err != nil || len(changes) == 0 {
		return nil, err
	}
	warnings := updateWarnings(ctx, plans, newest, lister)
	updated, err := config.Parse(edited)
	if err != nil {
		return nil, err
	}
	updated.LibName, updated.Dir = cfg.LibName, cfg.Dir
	return &LibraryUpdate{
		Name: cfg.LibName, File: file, Data: edited, Config: updated,
		Changes: changes, Warnings: warnings,
	}, nil
}

func cachedReleaseList(ctx context.Context, lister *discovery.ReleaseLister) releaseList {
	versions := map[string][]string{}
	return func(r discovery.Release) ([]string, error) {
		key := fmt.Sprintf("%s/%d", r.Series.Name(), discovery.VersionDepth(r.Version))
		if vs, ok := versions[key]; ok {
			return vs, nil
		}
		vs, err := lister.List(ctx, r)
		if err != nil {
			return nil, err
		}
		versions[key] = vs
		return vs, nil
	}
}

func planTargets(cfg *config.Config, list releaseList) ([]targetUpdate, int, error) {
	var plans []targetUpdate
	newest := -1
	for i := range cfg.Specs {
		plan, ok, err := planTarget(i, &cfg.Specs[i], list)
		if err != nil {
			return nil, -1, err
		}
		if !ok {
			continue
		}
		if plan.hasPrimary && (newest == -1 || discovery.CompareVersions(plan.primary.Version, plans[newest].primary.Version) > 0) {
			newest = len(plans)
		}
		plans = append(plans, plan)
	}
	return plans, newest, nil
}

func planTarget(index int, t *config.Target, list releaseList) (targetUpdate, bool, error) {
	releases := discovery.TargetReleases(t)
	if len(releases) == 0 {
		return targetUpdate{}, false, nil
	}
	plan := targetUpdate{index: index}
	patches, latest, changes, err := targetVersions(releases, list)
	if err != nil {
		return plan, false, err
	}
	plan.target = rewriteTarget(*t, patches)
	plan.changes = changes
	primary, ok := primaryRelease(t, releases)
	if !ok {
		return plan, true, nil
	}
	plan.primary, plan.hasPrimary = primary, true
	plan.primaryLatest = latest[primary.Series]
	if v := patches[primary.Series]; v != "" && t.Output != "" && sameVersion(t.Output, primary.Version) {
		plan.target.Output = v
	}
	if newSeriesTarget(t.Output, primary.Version, plan.primaryLatest) {
		addition := rewriteTarget(*t, latest)
		addition.Output = plan.primaryLatest
		plan.addition = &addition
	}
	return plan, true, nil
}

func targetVersions(releases []discovery.Release, list releaseList) (patches, latest map[discovery.Series]string, changes []string, err error) {
	patches = map[discovery.Series]string{}
	latest = map[discovery.Series]string{}
	for _, r := range releases {
		vs, err := list(r)
		if err != nil {
			return nil, nil, nil, xerrors.Newf("%s: %w", r.Series.Name(), err)
		}
		if len(vs) == 0 {
			continue
		}
		latest[r.Series] = vs[0]
		for _, v := range vs {
			if !discovery.SameMinor(r.Version, v) {
				continue
			}
			if discovery.CompareVersions(v, r.Version) > 0 {
				patches[r.Series] = v
				changes = append(changes, fmt.Sprintf("%s: %s -> %s", r.Series.Name(), r.Version, v))
			}
			break
		}
	}
	return patches, latest, changes, nil
}

func newSeriesTarget(output, current, latest string) bool {
	return output != "" && latest != "" && discovery.CompareVersions(latest, current) > 0 && !discovery.SameMinor(latest, current)
}

func applyTargetUpdates(data []byte, cfg *config.Config, plans []targetUpdate, newest int) ([]byte, []string, error) {
	edited := slices.Clone(data)
	var changes []string
	for i := range plans {
		p := &plans[i]
		var err error
		edited, err = applyTargetEdit(edited, cfg.Specs[p.index], p)
		if err != nil {
			return nil, nil, err
		}
		changes = append(changes, p.changes...)
	}
	// Prepend only after editing every existing target, so their array indices
	// still refer to the original document.
	if newest >= 0 && plans[newest].addition != nil {
		p := &plans[newest]
		var err error
		edited, err = manifest.PrependJSONValue(edited, []string{"specs"}, *p.addition)
		if err != nil {
			return nil, nil, err
		}
		changes = append(changes, fmt.Sprintf("%s: %s -> %s (new target)", p.primary.Series.Name(), p.primary.Version, p.primaryLatest))
	}
	return edited, changes, nil
}

func applyTargetEdit(edited []byte, original config.Target, p *targetUpdate) ([]byte, error) {
	base := []string{"specs", fmt.Sprintf("[%d]", p.index)}
	fields := []struct {
		key     string
		value   any
		changed bool
	}{
		{"output", p.target.Output, original.Output != p.target.Output},
		{"crds", p.target.Crds, !slices.Equal(original.Crds, p.target.Crds)},
		{"openapi", p.target.Openapi, !slices.Equal(original.Openapi, p.target.Openapi)},
		{"schema", p.target.Schema, original.Schema != p.target.Schema},
	}
	var err error
	for _, field := range fields {
		if !field.changed {
			continue
		}
		edited, err = manifest.SetJSONValue(edited, append(base, field.key), field.value)
		if err != nil {
			return nil, err
		}
	}
	return edited, nil
}

func updateWarnings(ctx context.Context, plans []targetUpdate, newest int, lister *discovery.ReleaseLister) []string {
	var warnings []string
	inspect := func(t config.Target) {
		unlisted, err := lister.Unlisted(ctx, &t)
		if err != nil {
			warnings = append(warnings, "cannot check for unlisted upstream files: "+err.Error())
		}
		warnings = append(warnings, unlisted...)
	}
	for i := range plans {
		if len(plans[i].changes) > 0 {
			inspect(plans[i].target)
		}
	}
	if newest >= 0 && plans[newest].addition != nil {
		inspect(*plans[newest].addition)
	}
	return warnings
}

func primaryRelease(t *config.Target, releases []discovery.Release) (discovery.Release, bool) {
	for _, r := range releases {
		if t.Output != "" && sameVersion(t.Output, r.Version) {
			return r, true
		}
	}
	if len(releases) == 1 {
		return releases[0], true
	}
	return discovery.Release{}, false
}

func rewriteTarget(t config.Target, versions map[discovery.Series]string) config.Target {
	t.Crds = slices.Clone(t.Crds)
	t.Openapi = slices.Clone(t.Openapi)
	rewrite := func(uri string) string {
		r, ok := discovery.ReleaseFromURL(uri)
		if !ok {
			return uri
		}
		v := versions[r.Series]
		if v == "" || discovery.CompareVersions(v, r.Version) <= 0 {
			return uri
		}
		updated, _ := discovery.RewriteRelease(uri, v)
		return updated
	}
	for i, uri := range t.Crds {
		t.Crds[i] = rewrite(uri)
	}
	for i, uri := range t.Openapi {
		t.Openapi[i] = rewrite(uri)
	}
	t.Schema = rewrite(t.Schema)
	return t
}
