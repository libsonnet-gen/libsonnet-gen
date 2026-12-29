// Package pipeline runs the generation steps for each library type:
//
//	source -> schema -> compiler -> library layout -> writer
//
// It is the programmatic counterpart of the CLI.
package pipeline

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"strings"

	"github.com/samber/lo"

	"github.com/mdobak/go-xerrors"

	"github.com/libsonnet-gen/libsonnet-gen/pkg/config"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/discovery"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/library"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/lock"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/source/fetch"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/source/helm"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/source/helm/credentials"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/writer"
)

// Options for config-driven generation.
type Options struct {
	// Versions restricts generation to these target outputs.
	Versions []string
	// HelmAuth configures access to private chart repositories/registries.
	HelmAuth credentials.Options
}

// FromConfigFile generates all targets of a config file. For a library using
// discover, versions recorded in a sibling libsonnet-gen.lock are replayed.
func FromConfigFile(ctx context.Context, path string, opts Options) error {
	cfg, err := config.Load(path)
	if err != nil {
		return err
	}
	if cfg.Discover != nil && len(cfg.Discover.Pinned) == 0 {
		if lk, err := lock.Read(cfg.Dir); err == nil {
			if locked := lk.Libraries[cfg.LibName]; locked != nil && len(locked.Versions) > 0 {
				PinFromLock(cfg, locked)
			}
		} else {
			slog.Warn("ignoring unreadable lock file", slog.String("dir", cfg.Dir), slog.Any("error", err))
		}
	}
	slog.Debug("loaded config", slog.String("file", path), slog.String("type", cfg.Type))
	return FromConfig(ctx, cfg, opts)
}

// PinFromLock makes cfg generate the versions recorded in locked: discovered
// versions at their refs and recorded URLs, and unversioned charts at their
// resolved versions.
func PinFromLock(cfg *config.Config, locked *lock.Library) {
	if g := cfg.Discover; g != nil {
		for _, out := range slices.Sorted(maps.Keys(locked.Versions)) {
			v := locked.Versions[out]
			var urls []string
			for _, u := range slices.Sorted(maps.Keys(v.Fetched)) {
				if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
					urls = append(urls, u)
				}
			}
			g.Pinned = append(g.Pinned, config.Pin{Version: v.Source, Ref: v.Ref, URLs: urls})
		}
		return
	}
	for i := range cfg.Specs {
		t := &cfg.Specs[i]
		if v := locked.Versions[t.Output]; v != nil && t.Helm != nil && t.Helm.Version == "" {
			t.Helm.Version = v.Source
		}
	}
}

// FromConfig generates all targets of a loaded config. A failing target does
// not stop the others; all failures are returned together.
func FromConfig(ctx context.Context, cfg *config.Config, opts Options) error {
	targets, err := Targets(ctx, cfg, opts)
	if err != nil {
		return err
	}
	if err := checkVersions(targets, opts.Versions); err != nil {
		return err
	}

	var errs error
	failed, generated := 0, 0
	for i := range targets {
		t := &targets[i]
		if len(opts.Versions) > 0 && !slices.Contains(opts.Versions, t.Output) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := Target(ctx, cfg, t, opts); err != nil {
			errs = xerrors.Append(errs, xerrors.Join(t.Output, err))
			failed++
			slog.Error("failed to generate version", slog.String("version", t.Output), slog.Any("error", err))
			continue
		}
		generated++
	}
	if errs != nil {
		return xerrors.Newf("%d of %d versions failed: %w", failed, failed+generated, errs)
	}
	return nil
}

// Targets returns the targets of cfg: its specs, or the targets found by its
// discover block.
func Targets(ctx context.Context, cfg *config.Config, opts Options) ([]config.Target, error) {
	if cfg.Discover == nil {
		return cfg.Specs, nil
	}
	listHelmVersions := func(ctx context.Context, repo, chart string) ([]string, error) {
		auth, err := credentials.FromConfig(opts.HelmAuth, cfg.Discover.Auth, cfg.Dir)
		if err != nil {
			return nil, err
		}
		return helm.ListVersions(ctx, repo, chart, auth)
	}
	d, err := discovery.New(*cfg.Discover, listHelmVersions)
	if err != nil {
		return nil, xerrors.Newf("discover: %w", err)
	}
	targets, err := d.Targets(ctx)
	if err != nil {
		return nil, xerrors.Newf("discover: %w", err)
	}
	return targets, nil
}

// checkVersions fails when a requested version is not a target.
func checkVersions(targets []config.Target, versions []string) error {
	if len(versions) == 0 {
		return nil
	}
	available := lo.Map(targets, func(t config.Target, _ int) string { return t.Output })
	if missing := lo.Without(versions, available...); len(missing) > 0 {
		slices.Sort(available)
		return xerrors.Newf("unknown version(s) %s; available: %s", strings.Join(missing, ", "), strings.Join(available, ", "))
	}
	slog.Info("restricting generation to versions", slog.Any("versions", versions))
	return nil
}

// Target generates a single target of cfg into <config dir>/<output>.
func Target(ctx context.Context, cfg *config.Config, t *config.Target, opts Options) error {
	files, err := Build(ctx, cfg, t, opts)
	if err != nil {
		return err
	}
	return writer.WriteDir(cfg.OutputDir(t), files, library.Entries())
}

// Build generates every file of a target, patches and extensions included,
// without writing anything. A Helm target's Pin records the chart version
// it resolved.
func Build(ctx context.Context, cfg *config.Config, t *config.Target, opts Options) (library.Files, error) {
	generated, err := Files(ctx, cfg, t, opts)
	if err != nil {
		return nil, err
	}
	return library.Assemble(generated,
		fetch.ResolvePath(cfg.Dir, cfg.PatchDir), fetch.ResolvePath(cfg.Dir, cfg.ExtensionDir))
}

// step generates the files of one target of a library type.
type step func(ctx context.Context, cfg *config.Config, t *config.Target, opts Options) (library.Files, error)

var steps = map[string]step{
	config.TypeKubernetes: kubernetesStep,
	config.TypeJSONSchema: jsonSchemaStep,
	config.TypeOpenAPI:    openAPIStep,
	config.TypeHelm:       helmStep,
}

// Files generates the files of a target (without patches and extensions).
func Files(ctx context.Context, cfg *config.Config, t *config.Target, opts Options) (library.Files, error) {
	s, ok := steps[cfg.Type]
	if !ok {
		return nil, xerrors.Newf("unsupported library type %q", cfg.Type)
	}
	return s(ctx, cfg, t, opts)
}

// singleFile is a library consisting of gen.libsonnet only.
func singleFile(lib string, err error) (library.Files, error) {
	if err != nil {
		return nil, err
	}
	return library.Files{library.IndexFile: lib}, nil
}
