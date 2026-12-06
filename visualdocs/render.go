// Package visualdocs renders the tool's declared manual for a terminal.
package visualdocs

import (
	"fmt"
	"io"
	"io/fs"
	"os"

	"charm.land/glamour/v2"
	"github.com/janearc/puzzlemouth/internal/policy"
	"github.com/janearc/puzzlemouth/pzm"
	"golang.org/x/term"
)

// Write emits Markdown to pipes and a rendered manual to a terminal.
func Write(out io.Writer, tool *pzm.Tool, examples fs.FS) error {
	page, err := tool.Markdown(examples)
	if err != nil {
		return err
	}
	if width := terminalWidth(out); width != noColumns {
		style := "dark"
		if _, off := os.LookupEnv("NO_COLOR"); off {
			style = "ascii"
		}
		renderer, err := glamour.NewTermRenderer(glamour.WithStandardStyle(style), glamour.WithWordWrap(width))
		if err != nil {
			return err
		}
		page, err = renderer.Render(page)
		if err != nil {
			return err
		}
	}
	_, err = fmt.Fprint(out, page)
	return err
}

// noColumns is the defined width when the output has no usable terminal size.
const noColumns = 0

// terminalWidth returns the usable line width or noColumns for plain output.
func terminalWidth(out io.Writer) int {
	if file, ok := out.(*os.File); ok {
		descriptor := int(file.Fd())
		if term.IsTerminal(descriptor) {
			width, _, _ := term.GetSize(descriptor)
			if width <= noColumns {
				return policy.Int("output-default-columns")
			}
			return width
		}
	}
	return noColumns
}
