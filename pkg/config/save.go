package config

import (
	"os"
	"path/filepath"

	"github.com/mdobak/go-xerrors"
)

// Save validates data as a library config and replaces file atomically.
// Nothing is written when the edited config is invalid.
func Save(file string, data []byte) (*Config, error) {
	name, err := NameFromFile(file)
	if err != nil {
		return nil, err
	}
	cfg, err := Parse(data)
	if err != nil {
		return nil, xerrors.Newf("the edited config is invalid (not written): %w", err)
	}
	abs, err := filepath.Abs(file)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(abs), "."+filepath.Base(abs)+".tmp-*")
	if err != nil {
		return nil, xerrors.Newf("write config: %w", err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return nil, xerrors.Newf("write config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return nil, xerrors.Newf("write config: %w", err)
	}
	if err := os.Chmod(tmp.Name(), st.Mode().Perm()); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp.Name(), abs); err != nil {
		return nil, xerrors.Newf("write config: %w", err)
	}
	cfg.LibName = name
	cfg.Dir = filepath.Dir(abs)
	return cfg, nil
}
