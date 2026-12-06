package fixture

import (
	"net"
	"os"
	"os/exec"
	"testing"
	"time"
)

//go:wasmimport wasi_snapshot_preview1 clock_res_get
func clockResolution(id uint32, result *uint64) uint32
func TestClock(t *testing.T) {
	if !time.Now().Equal(time.Unix(946684800, 0)) {
		t.Fatal("real wall clock")
	}
	var ns uint64
	if status := clockResolution(0, &ns); status != 0 || ns != 1 {
		t.Fatal("wall clock resolution", ns, status)
	}
}
func TestNetwork(t *testing.T)       { _, _ = net.Dial("tcp", "127.0.0.1:1") }
func TestListener(t *testing.T)      { _, _ = net.Listen("tcp", "127.0.0.1:0") }
func TestPacket(t *testing.T)        { _, _ = net.ListenPacket("udp", "127.0.0.1:0") }
func TestDirectProcess(t *testing.T) { _, _ = os.StartProcess("missing-tool", nil, &os.ProcAttr{}) }
func TestOptions(t *testing.T) {
	t.Run("present", func(t *testing.T) { t.Log("selected present") })
}
func TestGuestFailure(t *testing.T) { t.Error("guest failed") }
func TestProcess(t *testing.T)      { _ = exec.Command("missing-tool").Run() }
func TestDisk(t *testing.T)         { _, _ = os.ReadFile("/host-secret") }
