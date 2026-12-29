package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/mdobak/go-xerrors"
	"github.com/urfave/cli/v3"

	"github.com/libsonnet-gen/libsonnet-gen/pkg/config"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/discovery"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/install"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/lock"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/manifest"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/source/helm/credentials"
	"github.com/libsonnet-gen/libsonnet-gen/pkg/version"
)

func runUpdateFiles(ctx context.Context, c *cli.Command, patterns []string, auth credentials.Options) error {
	files, err := readLibraryFiles(c, patterns)
	if err != nil {
		return err
	}
	lister := newReleaseLister()
	type plannedUpdate struct {
		update  *install.LibraryUpdate
		refresh bool
	}
	updates := make([]plannedUpdate, len(files))
	originals := make([][]byte, len(files))
	var errs error
	for i, f := range files {
		originals[i] = f.data
		if f.lib.Config.Discover != nil {
			update, err := planDiscoverFileUpdate(ctx, f, auth)
			if err != nil {
				slog.Error("cannot plan update", slog.String("library", f.lib.Name), slog.Any("error", err))
				errs = xerrors.Append(errs, xerrors.Join(f.lib.Name, err))
				continue
			}
			if update == nil {
				slog.Info("up to date", slog.String("library", f.lib.Name))
				continue
			}
			updates[i] = plannedUpdate{update: update, refresh: true}
			continue
		}
		update, err := install.PlanLibraryUpdate(ctx, f.file, f.data, f.lib.Config, lister)
		if err != nil {
			slog.Error("cannot plan update", slog.String("library", f.lib.Name), slog.Any("error", err))
			errs = xerrors.Append(errs, xerrors.Join(f.lib.Name, err))
			continue
		}
		if update == nil {
			if len(discovery.Releases(f.lib.Config)) == 0 {
				slog.Info("not updatable", slog.String("library", f.lib.Name))
			} else {
				slog.Info("up to date", slog.String("library", f.lib.Name))
			}
			continue
		}
		for _, warning := range update.Warnings {
			slog.Warn("upstream source check", slog.String("library", update.Name), slog.String("warning", warning))
		}
		if len(update.Changes) == 0 {
			continue
		}
		updates[i] = plannedUpdate{update: update}
	}

	for i, planned := range updates {
		if planned.update == nil {
			continue
		}
		if err := installLibraryUpdate(ctx, planned.update, originals[i], planned.refresh, auth); err != nil {
			slog.Error("update failed; config restored", slog.String("library", planned.update.Name), slog.Any("error", err))
			errs = xerrors.Append(errs, xerrors.Join(planned.update.Name, err))
			continue
		}
		slog.Info(fmt.Sprintf("%s: %s", planned.update.Name, strings.Join(planned.update.Changes, ", ")))
	}
	return errs
}

func planDiscoverFileUpdate(ctx context.Context, f libraryFile, auth credentials.Options) (*install.LibraryUpdate, error) {
	if len(f.lib.Config.Discover.Versions) > 0 {
		versions, _, err := install.Candidates(ctx, f.lib.Config.Dir, f.lib, auth)
		if err != nil {
			return nil, err
		}
		if len(versions) == 0 {
			return nil, xerrors.Message("no versions match")
		}
		pin := install.Pin{Path: []string{"discover", "versions"}, Value: f.lib.Config.Discover.Versions}
		next, changed := install.Bumped(pin, versions[0])
		if !changed {
			return nil, nil
		}
		data, err := manifest.SetJSONValue(f.data, pin.Path, next)
		if err != nil {
			return nil, err
		}
		return &install.LibraryUpdate{
			Name:    f.lib.Name,
			File:    f.file,
			Data:    data,
			Config:  f.lib.Config,
			Changes: []string{fmt.Sprintf("%s -> %s", strings.Join(f.lib.Config.Discover.Versions, ","), versions[0])},
		}, nil
	}

	lk, err := lock.Read(f.lib.Config.Dir)
	if err != nil {
		return nil, err
	}
	row := install.Outdated(ctx, f.lib.Config.Dir, lk, f.lib, install.OutdatedOptions{HelmAuth: auth})[0]
	switch row.Status {
	case install.StatusError:
		return nil, xerrors.Message(row.Error)
	case install.StatusUpToDate:
		return nil, nil
	default:
		return &install.LibraryUpdate{
			Name:    f.lib.Name,
			File:    f.file,
			Data:    f.data,
			Config:  f.lib.Config,
			Changes: []string{"lock -> " + row.Latest},
		}, nil
	}
}

func installLibraryUpdate(ctx context.Context, update *install.LibraryUpdate, original []byte, refresh bool, auth credentials.Options) error {
	lockFile := filepath.Join(update.Config.Dir, lock.FileName)
	oldLock, readErr := os.ReadFile(lockFile)
	hadLock := readErr == nil
	if readErr != nil && !errors.Is(readErr, fs.ErrNotExist) {
		return readErr
	}
	configChanged := !bytes.Equal(update.Data, original)
	cfg := update.Config
	if configChanged {
		var err error
		cfg, err = config.Save(update.File, update.Data)
		if err != nil {
			return err
		}
	}
	m := &manifest.Manifest{
		File:      update.File,
		Root:      cfg.Dir,
		Libraries: []manifest.Library{{Name: cfg.LibName, Config: cfg}},
	}
	results, runErr := install.Run(ctx, m, install.Options{
		Names: []string{cfg.LibName}, Refresh: refresh, Force: true, Generator: version.Get(), HelmAuth: auth,
	})
	if runErr == nil {
		for _, r := range results {
			if r.Outcome == install.Failed {
				runErr = r.Err
				break
			}
		}
	}
	if runErr == nil {
		return nil
	}

	var restoreErr error
	if configChanged {
		_, restoreErr = config.Save(update.File, original)
	}
	if hadLock {
		if err := os.WriteFile(lockFile, oldLock, 0o644); err != nil {
			restoreErr = xerrors.Append(restoreErr, err)
		}
	} else if err := os.Remove(lockFile); err != nil && !errors.Is(err, fs.ErrNotExist) {
		restoreErr = xerrors.Append(restoreErr, err)
	}
	return xerrors.Append(runErr, restoreErr)
}
