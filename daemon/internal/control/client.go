// Package control implements the daemon's authenticated loopback transport
// and detached process readiness protocol.
package control

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/janearc/puzzlemouth/internal/policy"
)

// Endpoint identifies the fixed IPv4 loopback port of one service.
type Endpoint uint16

// Address returns the local TCP address for both server and client.
func (endpoint Endpoint) Address() string { return fmt.Sprintf("127.0.0.1:%d", endpoint) }

// TokenFile names the private credential shared by the running service and its controls.
const TokenFile = "daemon.token"

type status struct {
	PID int `json:"pid"`
}

var controlClient = http.Client{Timeout: time.Duration(policy.Int("daemon-client-seconds")) * time.Second, CheckRedirect: keepResponse}

// request authenticates a loopback control request with the service token.
func (endpoint Endpoint) Request(ctx context.Context, dir, method, action string, out io.Writer) error {
	token, err := os.ReadFile(filepath.Join(dir, TokenFile))
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://"+endpoint.Address()+"/"+action, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+string(token))
	res, err := controlClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("daemon %s: %s", action, res.Status)
	}
	_, err = io.Copy(out, res.Body)
	return err
}

// Executable looks up a path to the current command.
type Executable func() (string, error)

// ServeCommand constructs the detached invocation from the current executable.
func (executable Executable) ServeCommand() (*exec.Cmd, error) {
	path, err := executable()
	if err != nil {
		return nil, err
	}
	return exec.Command(path, "serve"), nil
}

var readinessInterval = time.Duration(policy.Int("daemon-readiness-ms")) * time.Millisecond

// Launch waits until the health endpoint reports the new child's process ID.
func (endpoint Endpoint) Launch(ctx context.Context, command func() (*exec.Cmd, error), dir string, out io.Writer) error {
	cmd, err := command()
	if err != nil {
		return err
	}
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	const childResult = 1 // Defined capacity for the single child wait result.
	done := make(chan error, childResult)
	go waitForChild(cmd, done)
	tick := time.NewTicker(readinessInterval)
	defer tick.Stop()
	for {
		select {
		case err := <-done:
			if err == nil {
				return errors.New("service exited before ready")
			}
			return err
		case <-ctx.Done():
			_ = cmd.Process.Kill()
			<-done
			return fmt.Errorf("service startup: %w", ctx.Err())
		case <-tick.C:
			var healthBody bytes.Buffer
			var st status
			if err := endpoint.Request(ctx, dir, http.MethodGet, "health", &healthBody); err == nil && json.Unmarshal(healthBody.Bytes(), &st) == nil && st.PID == cmd.Process.Pid {
				_, err := fmt.Fprintf(out, "started service %d\n", st.PID)
				return err
			}
		}
	}
}

// keepResponse prevents forwarding bearer credentials to redirects.
func keepResponse(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// waitForChild reaps a started process exactly once.
func waitForChild(cmd *exec.Cmd, done chan<- error) { done <- cmd.Wait() }
