//go:build !unix && !windows

package control

import "os/exec"

// detach leaves process creation to the host on platforms without a detach implementation.
func detach(*exec.Cmd) {}
