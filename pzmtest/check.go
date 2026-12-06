package pzmtest

import (
	"context"
	"os"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/pzmtest/internal/mockproject"
)

// CheckProject checks parser imports, generated mocks and exact gomock
// expectations under root, then runs the tool examples and CPU workloads.
func CheckProject(ctx context.Context, root, examples string, tool *pzm.Tool, workloads ...pzm.CPUWorkload) error {
	if err := pzm.CheckParserImports(os.DirFS(root)); err != nil {
		return err
	}
	if err := Mocks(ctx, root, false); err != nil {
		return err
	}
	if err := mockproject.CheckCalls(ctx, root); err != nil {
		return err
	}
	return tool.Examples(os.DirFS(examples), workloads...)
}
