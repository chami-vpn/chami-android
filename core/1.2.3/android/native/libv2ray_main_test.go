package libv2ray

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"

	corefilesystem "github.com/xtls/xray-core/common/platform/filesystem"
)

type testCoreCallbacks struct{}

func (testCoreCallbacks) Startup() int                 { return 0 }
func (testCoreCallbacks) Shutdown() int                { return 0 }
func (testCoreCallbacks) OnEmitStatus(int, string) int { return 0 }

func TestCoreStartsOnExplicitLoopbackPort(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}

	config := fmt.Sprintf(`{
		"log":{"loglevel":"none"},
		"inbounds":[{"tag":"app-http","listen":"127.0.0.1","port":%d,"protocol":"http"}],
		"outbounds":[{"protocol":"freedom","settings":{"firewall":[{"action":"block","logLevel":"none","delay":0}]}}]
	}`, port)
	controller := NewCoreController(testCoreCallbacks{})
	t.Cleanup(func() { _ = controller.StopLoop() })
	if err := controller.StartLoop(config, 0); err != nil {
		t.Fatal(err)
	}
	address := net.JoinHostPort("127.0.0.1", fmt.Sprint(port))
	conn, err := net.Dial("tcp4", address)
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()

	if err := controller.StopLoop(); err != nil {
		t.Fatal(err)
	}
	if conn, err := net.Dial("tcp4", address); err == nil {
		_ = conn.Close()
		t.Fatal("listener is still reachable after stopping Xray")
	}
}

func TestCoreIsRunningRaceFree(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()

	config := fmt.Sprintf(`{
		"log":{"loglevel":"none"},
		"inbounds":[{"tag":"app-http","listen":"127.0.0.1","port":%d,"protocol":"http"}],
		"outbounds":[{"protocol":"freedom","settings":{"firewall":[{"action":"block","logLevel":"none","delay":0}]}}]
	}`, port)
	controller := NewCoreController(testCoreCallbacks{})
	t.Cleanup(func() { _ = controller.StopLoop() })

	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 200 {
			_ = controller.IsRunning()
		}
	}()
	if err := controller.StartLoop(config, 0); err != nil {
		t.Fatal(err)
	}
	if !controller.IsRunning() {
		t.Fatal("expected core to report running")
	}
	if err := controller.StopLoop(); err != nil {
		t.Fatal(err)
	}
	if controller.IsRunning() {
		t.Fatal("expected core to report stopped")
	}
	<-done
}

func TestFileReaderBlocksPathTraversal(t *testing.T) {
	parent := t.TempDir()
	allowed := filepath.Join(parent, "geo")
	if err := os.MkdirAll(allowed, 0o755); err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(allowed, "sample.dat")
	outside := filepath.Join(parent, "secret.txt")
	if err := os.WriteFile(inside, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	symlink := filepath.Join(allowed, "link.dat")
	if err := os.Symlink(outside, symlink); err != nil {
		t.Fatal(err)
	}

	InitCoreEnv(allowed, "")
	t.Cleanup(func() {
		assetRootMu.Lock()
		assetRoot = ""
		assetRootMu.Unlock()
	})

	data, err := corefilesystem.ReadFile(inside)
	if err != nil {
		t.Fatalf("expected allowed file to open: %v", err)
	}
	if string(data) != "ok" {
		t.Fatalf("unexpected content %q", string(data))
	}

	for _, bad := range []string{
		filepath.Join(allowed, "..", "secret.txt"),
		outside,
		allowed,
		symlink,
	} {
		if _, err := corefilesystem.ReadFile(bad); err == nil {
			t.Fatalf("expected path %q to be rejected", bad)
		}
	}

	assetRootMu.Lock()
	assetRoot = ""
	assetRootMu.Unlock()
	if _, err := corefilesystem.ReadFile(outside); err == nil {
		t.Fatalf("expected unconfigured assetRoot to reject %q", outside)
	}
}
