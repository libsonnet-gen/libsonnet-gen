package cmd

import (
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
	updates := make([]*install.LibraryUpdate, len(files))
	originals := make([][]byte, len(files))
	var errs error
	for i, f := range files {
		originals[i] = f.data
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
		updates[i] = update
	}

	for i, update := range updates {
		if update == nil {
			continue
		}
		if err := installLibraryUpdate(ctx, update, originals[i], auth); err != nil {
			slog.Error("update failed; config restored", slog.String("library", update.Name), slog.Any("error", err))
			errs = xerrors.Append(errs, xerrors.Join(update.Name, err))
			continue
		}
		slog.Info(fmt.Sprintf("%s: %s", update.Name, strings.Join(update.Changes, ", ")))
	}
	return errs
}

func installLibraryUpdate(ctx context.Context, update *install.LibraryUpdate, original []byte, auth credentials.Options) error {
	lockFile := filepath.Join(update.Config.Dir, lock.FileName)
	oldLock, readErr := os.ReadFile(lockFile)
	hadLock := readErr == nil
	if readErr != nil && !errors.Is(readErr, fs.ErrNotExist) {
		return readErr
	}
	cfg, err := config.Save(update.File, update.Data)
	if err != nil {
		return err
	}
	m := &manifest.Manifest{
		File:      update.File,
		Root:      cfg.Dir,
		Libraries: []manifest.Library{{Name: cfg.LibName, Config: cfg}},
	}
	results, runErr := install.Run(ctx, m, install.Options{
		Names: []string{cfg.LibName}, Force: true, Generator: version.Get(), HelmAuth: auth,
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

	_, restoreErr := config.Save(update.File, original)
	if hadLock {
		if err := os.WriteFile(lockFile, oldLock, 0o644); err != nil {
			restoreErr = xerrors.Append(restoreErr, err)
		}
	} else if err := os.Remove(lockFile); err != nil && !errors.Is(err, fs.ErrNotExist) {
		restoreErr = xerrors.Append(restoreErr, err)
	}
	return xerrors.Append(runErr, restoreErr)
}
