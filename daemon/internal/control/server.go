package control

import (
	"net/http"
	"time"

	"github.com/janearc/puzzlemouth/internal/policy"
)

// Server bounds header reads, writes and idle connections on the control port.
func Server(handler http.Handler) *http.Server {
	return &http.Server{
		Handler: handler, ReadHeaderTimeout: time.Duration(policy.Int("daemon-header-seconds")) * time.Second,
		WriteTimeout: time.Duration(policy.Int("daemon-write-seconds")) * time.Second, IdleTimeout: time.Duration(policy.Int("daemon-idle-seconds")) * time.Second,
	}
}
