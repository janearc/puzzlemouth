package pzm

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/janearc/puzzlemouth/config"
)

// Configure declares a tool's config and returns its typed call accessor.
// defaults constructs fresh values for each invocation. A missing file
// retains the defaults. Invalid settings prevent the handler from running.
func Configure[Settings any](tool *Tool, defaults func() Settings) func(Call) Settings {
	tool.invalidatePlan()
	schema, err := config.NewSchema[Settings]()
	switch {
	case err != nil:
		tool.refused = append(tool.refused, err)
	case defaults == nil:
		tool.refused = append(tool.refused, errors.New("config needs a defaults constructor"))
	case tool.configuration != nil:
		tool.refused = append(tool.refused, errors.New("config already declared"))
	default:
		tool.configuration = configFile[Settings]{string(tool.name) + "/config", defaults, schema}
	}
	return callSettings[Settings]
}

// callSettings returns the typed settings created by the configuration declaration.
func callSettings[Settings any](call Call) Settings { return call.config.(Settings) }

// declaredConfig uses the same schema for reading settings and documenting them.
type declaredConfig interface {
	load(fs.FS) (any, error)
	Settings() []config.Setting
}

// configFile owns the schema and defaults for one tool's settings file.
type configFile[Settings any] struct {
	path     string
	defaults func() Settings
	schema   *config.Schema[Settings]
}

// Settings returns the same declarations the typed reader accepts.
func (file configFile[Settings]) Settings() []config.Setting { return file.schema.Settings() }

// load applies present settings to a fresh set of defaults.
func (file configFile[Settings]) load(files fs.FS) (any, error) {
	value := file.defaults()
	path := file.path
	var raw []byte
	var err error
	if files == nil {
		home, homeErr := os.UserHomeDir()
		if homeErr != nil {
			return value, nil
		}
		path = filepath.Join(home, ".config", path)
		raw, err = os.ReadFile(path)
	} else {
		raw, err = fs.ReadFile(files, path)
	}
	if errors.Is(err, os.ErrNotExist) {
		return value, nil
	}
	if err != nil {
		return nil, err
	}
	err = file.schema.Read(path, raw, &value)
	return value, err
}

// Open reads a file argument. A single dash borrows the call's input. Closing
// that reader leaves the input available to its owner.
func (call Call) Open(path string) (io.ReadCloser, error) {
	if path == "-" {
		return io.NopCloser(call.In()), nil
	}
	return os.Open(path)
}

// StatePath locates the tool's state directory without creating it.
func (call Call) StatePath() (string, error) {
	if call.toolName == "" {
		return "", fmt.Errorf("call has no tool")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "state", call.toolName), nil
}

// StateDir creates the tool’s state directory on first use.
func (call Call) StateDir() (string, error) {
	dir, err := call.StatePath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	return dir, nil
}
