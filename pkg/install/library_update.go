package install

import (
	"context"
	"fmt"
	"slices"
	"strings"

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
	primaryLatest discovery.VersionRef
	hasPrimary    bool
	changes       []string
	warnings      []string
}

type releaseList func(discovery.Release) ([]discovery.VersionRef, error)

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
	if err != nil {
		return nil, err
	}
	warnings := updateWarnings(ctx, plans, newest, lister)
	if len(changes) == 0 && len(warnings) == 0 {
		return nil, nil
	}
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
	versions := map[string][]discovery.VersionRef{}
	return func(r discovery.Release) ([]discovery.VersionRef, error) {
		key := fmt.Sprintf("%s/%d", r.Series.Name(), discovery.VersionDepth(r.Version))
		if vs, ok := versions[key]; ok {
			return vs, nil
		}
		vs, err := lister.ListRefs(ctx, r)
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
		for _, r := range releases {
			if newSeriesTarget(t.Output, r.Version, latest[r.Series]) {
				plan.warnings = append(plan.warnings, fmt.Sprintf("%s: new series %s requires manual output selection for target %s", r.Series.Name(), latest[r.Series].Version, t.Output))
			}
		}
		return plan, true, nil
	}
	plan.primary, plan.hasPrimary = primary, true
	plan.primaryLatest = latest[primary.Series]
	if v := patches[primary.Series]; v.Version != "" && outputVersionIndex(t.Output, primary.Version) >= 0 {
		plan.target.Output = replaceOutputVersion(t.Output, primary.Version, v.Version)
	}
	if newSeriesTarget(t.Output, primary.Version, plan.primaryLatest) {
		addition := rewriteTarget(*t, latest)
		addition.Output = replaceOutputVersion(t.Output, primary.Version, plan.primaryLatest.Version)
		if outputVersionIndex(t.Output, primary.Version) < 0 {
			addition.Output = plan.primaryLatest.Version
		}
		plan.addition = &addition
	}
	return plan, true, nil
}

func targetVersions(releases []discovery.Release, list releaseList) (patches, latest map[discovery.Series]discovery.VersionRef, changes []string, err error) {
	patches = map[discovery.Series]discovery.VersionRef{}
	latest = map[discovery.Series]discovery.VersionRef{}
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
			if !discovery.SameMinor(r.Version, v.Version) {
				continue
			}
			if discovery.CompareVersions(v.Version, r.Version) > 0 {
				patches[r.Series] = v
				changes = append(changes, fmt.Sprintf("%s: %s -> %s", r.Series.Name(), r.Version, v.Version))
			}
			break
		}
	}
	return patches, latest, changes, nil
}

func newSeriesTarget(output, current string, latest discovery.VersionRef) bool {
	return output != "" && latest.Version != "" && discovery.CompareVersions(latest.Version, current) > 0 && !discovery.SameMinor(latest.Version, current)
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
	// still refer to the original document. Reverse the additions to preserve
	// the variants' original relative order in the final array.
	for i := len(plans) - 1; i >= 0; i-- {
		if !newestVariant(plans, i, newest) {
			continue
		}
		p := &plans[i]
		var err error
		edited, err = manifest.PrependJSONValue(edited, []string{"specs"}, *p.addition)
		if err != nil {
			return nil, nil, err
		}
		changes = append(changes, fmt.Sprintf("%s: %s -> %s (new target)", p.primary.Series.Name(), p.primary.Version, p.primaryLatest.Version))
	}
	return edited, changes, nil
}

func newestVariant(plans []targetUpdate, index, newest int) bool {
	if newest < 0 || index < 0 || !plans[index].hasPrimary || plans[index].addition == nil {
		return false
	}
	return discovery.CompareVersions(plans[index].primary.Version, plans[newest].primary.Version) == 0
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
	for i := range plans {
		warnings = append(warnings, plans[i].warnings...)
	}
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
	for i := len(plans) - 1; i >= 0; i-- {
		if newestVariant(plans, i, newest) {
			inspect(*plans[i].addition)
		}
	}
	return warnings
}

func outputVersionIndex(output, version string) int {
	if output == "" || version == "" {
		return -1
	}
	for offset := 0; offset < len(output); {
		i := strings.Index(output[offset:], version)
		if i < 0 {
			return -1
		}
		i += offset
		end := i + len(version)
		if (i == 0 || versionEdge(output[i-1])) && (end == len(output) || versionEdge(output[end])) {
			return i
		}
		offset = end
	}
	return -1
}

func versionEdge(c byte) bool {
	return (c < '0' || c > '9') && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && c != '.'
}

func replaceOutputVersion(output, current, replacement string) string {
	i := outputVersionIndex(output, current)
	if i < 0 {
		return output
	}
	return output[:i] + replacement + output[i+len(current):]
}

func primaryRelease(t *config.Target, releases []discovery.Release) (discovery.Release, bool) {
	for _, r := range releases {
		if outputVersionIndex(t.Output, r.Version) >= 0 {
			return r, true
		}
	}
	if len(releases) == 1 {
		return releases[0], true
	}
	return discovery.Release{}, false
}

func rewriteTarget(t config.Target, versions map[discovery.Series]discovery.VersionRef) config.Target {
	t.Crds = slices.Clone(t.Crds)
	t.Openapi = slices.Clone(t.Openapi)
	rewrite := func(uri string) string {
		r, ok := discovery.ReleaseFromURL(uri)
		if !ok {
			return uri
		}
		v := versions[r.Series]
		if v.Version == "" || discovery.CompareVersions(v.Version, r.Version) <= 0 {
			return uri
		}
		updated, _ := discovery.RewriteRelease(uri, v.Ref)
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
