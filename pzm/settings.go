package pzm

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/janearc/puzzlemouth/config"
	"github.com/janearc/puzzlemouth/internal/who"
	"github.com/janearc/puzzlemouth/verb"
)

// pzmFile declares the signer keys and help width accepted in ~/.config/pzm/config.
type pzmFile struct {
	Signers []who.Signer `config:"signer,1,tail" help:"a person whose signature on a build --who vouches for"`
	Width   verb.Width   `config:"help-width,1" help:"the most characters a line of help may have"`
}

// schema is what pzmFile may say, made once.
var schema = must(config.NewSchema[pzmFile]())

// must checks a schema declared by this package during initialization.
func must[File any](made *config.Schema[File],
	err error) *config.Schema[File] {
	if err != nil {
		panic(err)
	}
	return made
}

// settings holds the signer keys and help width read from Puzzlemouth's config.
// The defaults trust no signers and use verb.DefaultHelpWidth.
type settings struct {
	path     string // where the config is, or would be
	homeless error  // why there is no home to hold one; nil with a home
	signers  who.Signers
	width    verb.Width
}

// settings returns the shared parser settings and any error encountered loading them.
func (tool *Tool) settings() (*settings, error) { return tool.loadSettings() }

// configPath resolves ~/.config/pzm/config without creating it.
func configPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "pzm", "config"), nil
}

// readSettings loads the framework config. A missing home or file yields
// default settings. An unreadable or invalid file fails the entire read.
func readSettings() (*settings, error) {
	path, err := configPath()
	if err != nil {
		width := verb.DefaultHelpWidth
		return &settings{homeless: err, width: width}, nil
	}
	raw, err := os.ReadFile(path)
	return parseSettings(path, raw, err)
}

// parseSettings keeps the default help width when the settings file is absent.
func parseSettings(path string, raw []byte, err error) (*settings, error) {
	if errors.Is(err, os.ErrNotExist) {
		return &settings{path: path, width: verb.DefaultHelpWidth}, nil
	}
	if err != nil {
		return nil, err
	}
	file := pzmFile{Width: verb.DefaultHelpWidth}
	if err := schema.Read(path, raw, &file); err != nil {
		return nil, err
	}
	vouched, err := vouchFor(path, file.Signers)
	if err != nil {
		return nil, err
	}
	return &settings{path: path, signers: *vouched, width: file.Width}, nil
}

// vouchFor collects the configured signers and reports every duplicate with its location.
func vouchFor(path string, each []who.Signer) (*who.Signers, error) {
	var refused []error
	vouched := new(who.Signers)
	for _, signer := range each {
		if err := signer.Vouch(vouched); err != nil {
			at := signer.LineNumber()
			named := fmt.Errorf("%s:%d: signer: %w", path, at, err)
			refused = append(refused, named)
		}
	}
	if err := errors.Join(refused...); err != nil {
		return nil, err
	}
	return vouched, nil
}

// helpRefusals reports verb and flag descriptions exceeding the configured width.
func (tool *Tool) helpRefusals(width verb.Width) []error {
	var refused []error
	for _, each := range tool.flags {
		refused = append(refused, flagHelpRefusal(each, width)...)
	}
	for _, each := range tool.verbs {
		help := verb.Help(each.verb.Help())
		if err := verb.TooLong(help, width); err != nil {
			name := each.verb.Name()
			named := fmt.Errorf("verb %s: %w", name, err)
			refused = append(refused, named)
		}
		for _, own := range each.flags {
			more := flagHelpRefusal(own, width)
			refused = append(refused, more...)
		}
	}
	return refused
}

// flagHelpRefusal is why a flag's help is over width, or nothing.
func flagHelpRefusal(each Flag, width verb.Width) []error {
	help := verb.Help(each.declared.Help())
	err := verb.TooLong(help, width)
	if err == nil {
		return nil
	}
	long := each.declared.Long()
	return []error{fmt.Errorf("flag %s: %w", long, err)}
}
