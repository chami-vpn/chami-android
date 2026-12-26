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

func TestCoreNilCallbackHandlerAndTunFdUnset(t *testing.T) {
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

	controller := NewCoreController(nil)
	t.Cleanup(func() { _ = controller.StopLoop() })
	if err := controller.StartLoop(config, 42); err != nil {
		t.Fatalf("StartLoop with nil callback failed: %v", err)
	}
	if got := os.Getenv(tunFdKey); got != "" {
		t.Fatalf("expected %s to be unset after StartLoop, got %q", tunFdKey, got)
	}
	if err := controller.StopLoop(); err != nil {
		t.Fatalf("StopLoop with nil callback failed: %v", err)
	}
}

func TestRecoverToErrorCatchesPanic(t *testing.T) {
	run := func() (err error) {
		defer recoverToError(&err)
		panic("boom")
	}
	err := run()
	if err == nil {
		t.Fatal("expected error from recovered panic")
	}
}

func TestValidateConfigDoesNotMutateEnv(t *testing.T) {
	const envKey = "CHAMI_VALIDATE_CONFIG_NO_MUTATE"
	if err := os.Unsetenv(envKey); err != nil {
		t.Fatal(err)
	}
	if err := os.Unsetenv("HYSTERIA_BBR_DEBUG"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Unsetenv(envKey)
		_ = os.Unsetenv("HYSTERIA_BBR_DEBUG")
	})

	raw := `{
		"env": {"CHAMI_VALIDATE_CONFIG_NO_MUTATE": "should-not-stick"},
		"outbounds": [{
			"protocol": "hysteria",
			"settings": {"version": 2, "address": "127.0.0.1", "port": 443},
			"streamSettings": {
				"network": "hysteria",
				"hysteriaSettings": {"version": 2, "auth": "secret", "congestion": "bbr", "debug": true}
			}
		}]
	}`
	if err := ValidateConfig(raw); err != nil {
		t.Fatalf("ValidateConfig failed on valid config: %v", err)
	}
	if got, ok := os.LookupEnv(envKey); ok {
		t.Fatalf("ValidateConfig mutated %s=%q", envKey, got)
	}
	if got, ok := os.LookupEnv("HYSTERIA_BBR_DEBUG"); ok {
		t.Fatalf("ValidateConfig mutated HYSTERIA_BBR_DEBUG=%q", got)
	}
	if err := ValidateConfig(`{"outbounds":[{"protocol":"freedom","streamSettings":{"network":"xhttp","xhttpSettings":{"sessionIDTable":"hex","sessionIDLength":"100000000"}}}]}`); err == nil {
		t.Fatal("expected ValidateConfig to reject oversized sessionIDLength")
	}
}

func TestStopLoopBeforeStartLoopCancelsStartup(t *testing.T) {
	controller := NewCoreController(testCoreCallbacks{})
	if err := controller.StopLoop(); err != nil {
		t.Fatalf("pre-start StopLoop failed: %v", err)
	}
	err := controller.StartLoop(`{"log":{"loglevel":"none"},"outbounds":[{"protocol":"freedom"}]}`, 0)
	if err == nil {
		_ = controller.StopLoop()
		t.Fatal("expected StartLoop to be canceled after pre-start StopLoop")
	}
	if controller.IsRunning() {
		t.Fatal("expected controller not to be running after canceled StartLoop")
	}
}
