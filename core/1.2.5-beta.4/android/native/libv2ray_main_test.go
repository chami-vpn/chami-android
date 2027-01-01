package libv2ray

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/xtls/xray-core/common/geodata"
	corefilesystem "github.com/xtls/xray-core/common/platform/filesystem"
	"google.golang.org/protobuf/proto"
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

func TestMobileConfigGuards(t *testing.T) {
	for _, key := range []string{"HYSTERIA_BBR_DEBUG", "HYSTERIA_BRUTAL_DEBUG", "CHAMI_ENV_TEST"} {
		t.Setenv(key, "unchanged")
	}
	raw := `{"env":{"CHAMI_ENV_TEST":"unsafe"},"outbounds":[{"protocol":"freedom","streamSettings":{"finalmask":{"quicParams":{"debug":true}}}}]}`
	if err := ValidateConfig(raw); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"HYSTERIA_BBR_DEBUG", "HYSTERIA_BRUTAL_DEBUG", "CHAMI_ENV_TEST"} {
		if got := os.Getenv(key); got != "unchanged" {
			t.Fatalf("%s changed to %q", key, got)
		}
	}
	for _, stream := range []string{
		`{"xhttpSettings":{"sessionIDTable":"hex","sessionIDLength":"16-257"}}`,
		`{"splithttpSettings":{"extra":{"sessionIDTable":"hex","sessionIDLength":257}}}`,
		`{"xhttpSettings":{"downloadSettings":{"xhttpSettings":{"sessionIDTable":"hex","sessionIDLength":257}}}}`,
	} {
		if err := ValidateConfig(`{"outbounds":[{"protocol":"freedom","streamSettings":` + stream + `}]}`); err == nil {
			t.Fatalf("accepted out-of-range XHTTP settings: %s", stream)
		}
	}
	for _, raw := range []string{`{"outbounds":[{"protocol":"unknown-protocol"}]}`, `{}` + `{}`} {
		if err := ValidateConfig(raw); err == nil {
			t.Fatalf("accepted invalid config %s", raw)
		}
	}
	if err := ValidateConfig(`{"outbounds":[{"protocol":"freedom","streamSettings":{"network":"xhttp","xhttpSettings":{"sessionIDTable":"hex","sessionIDLength":"16-32"}}}]}`); err != nil {
		t.Fatal(err)
	}
}

func TestXHTTPDefaultIDLength(t *testing.T) {
	// Without a custom table the client uses UUIDs and the length defaults to zero.
	if err := ValidateConfig(`{"outbounds":[{"protocol":"freedom","streamSettings":{"network":"xhttp","xhttpSettings":{"sessionIDLength":0}}}]}`); err != nil {
		t.Fatal(err)
	}
}

func TestGeoValidationAndLiveReload(t *testing.T) {
	root := t.TempDir()
	t.Setenv(coreAsset, root)
	t.Setenv(coreCert, root)
	InitCoreEnv(root, "")
	t.Cleanup(func() {
		assetRootMu.Lock()
		assetRoot = ""
		assetRootMu.Unlock()
	})
	write := func(dir, file string, msg proto.Message) {
		t.Helper()
		raw, err := proto.Marshal(msg)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, file), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	writePair := func(dir string, octet byte, host string) {
		t.Helper()
		write(dir, "geoip.dat", &geodata.GeoIPList{Entry: []*geodata.GeoIP{{
			Code: "PRIVATE", Cidr: []*geodata.CIDR{{Ip: []byte{octet, 0, 0, 0}, Prefix: 8}},
		}}})
		write(dir, "geosite.dat", &geodata.GeoSiteList{Entry: []*geodata.GeoSite{{
			Code: "CN", Domain: []*geodata.Domain{{Type: geodata.Domain_Full, Value: host}},
		}}})
	}
	writePair(root, 10, "before.test")
	if err := ReloadGeoData(); err != nil {
		t.Fatal(err)
	}
	ips, err := geodata.ParseIPRules([]string{"geoip:private"})
	if err != nil {
		t.Fatal(err)
	}
	ip, err := geodata.IPReg.BuildIPMatcher(ips)
	if err != nil {
		t.Fatal(err)
	}
	sites, err := geodata.ParseDomainRules([]string{"geosite:cn"}, geodata.Domain_Substr)
	if err != nil {
		t.Fatal(err)
	}
	site, err := geodata.DomainReg.BuildDomainMatcher(sites)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"geoip.dat", "geosite.dat"} {
		bad, err := os.MkdirTemp(root, "bad-")
		if err != nil {
			t.Fatal(err)
		}
		writePair(bad, 11, "bad.test")
		if err := os.WriteFile(filepath.Join(bad, file), []byte{0xff}, 0600); err != nil {
			t.Fatal(err)
		}
		if err := ValidateGeoData(filepath.Base(bad)); err == nil {
			t.Fatalf("accepted broken %s", file)
		}
	}
	candidate, err := os.MkdirTemp(root, "candidate-")
	if err != nil {
		t.Fatal(err)
	}
	writePair(candidate, 11, "after.test")
	if err := ValidateGeoData(filepath.Base(candidate)); err != nil {
		t.Fatal(err)
	}
	if !ip.Match(net.IP{10, 0, 0, 1}) || !site.MatchAny("before.test") || site.MatchAny("after.test") {
		t.Fatal("validation affected live Geo rules")
	}
	for _, name := range []string{"geoip.dat", "geosite.dat"} {
		if err := os.Rename(filepath.Join(candidate, name), filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(candidate); err != nil {
		t.Fatal(err)
	}
	if err := ReloadGeoData(); err != nil {
		t.Fatal(err)
	}
	if ip.Match(net.IP{10, 0, 0, 1}) || !ip.Match(net.IP{11, 0, 0, 1}) || site.MatchAny("before.test") || !site.MatchAny("after.test") {
		t.Fatal("live Geo rules were not reloaded")
	}
}
