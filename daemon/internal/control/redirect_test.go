package control_test

import (
	"io"

	"github.com/janearc/puzzlemouth/daemon/internal/control"

	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestControlRefusesRedirect(t *testing.T) {
	sink := httptest.NewServer(redirectTrap{t})
	defer sink.Close()
	server := httptest.NewServer(redirectTo(sink.URL))
	defer server.Close()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, control.TokenFile), []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	service := endpointOf(server.Listener)
	if err := service.Request(t.Context(), dir, "GET", "status", io.Discard); err == nil || !strings.Contains(err.Error(), "302") {
		t.Fatal(err)
	}
}

type redirectTrap struct{ t *testing.T }

func (trap redirectTrap) ServeHTTP(http.ResponseWriter, *http.Request) {
	trap.t.Error("followed redirect")
}

type redirectTo string

func (url redirectTo) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	http.Redirect(response, request, string(url), http.StatusFound)
}
