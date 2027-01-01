package libv2ray

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	coreapplog "github.com/xtls/xray-core/app/log"
	"github.com/xtls/xray-core/common/geodata"
	corecommlog "github.com/xtls/xray-core/common/log"
	corefilesystem "github.com/xtls/xray-core/common/platform/filesystem"
	core "github.com/xtls/xray-core/core"
	_ "github.com/xtls/xray-core/main/distro/all"
	mobasset "golang.org/x/mobile/asset"
)

// Constants for environment variables
const (
	coreAsset   = "xray.location.asset"
	coreCert    = "xray.location.cert"
	xudpBaseKey = "xray.xudp.basekey"
	tunFdKey    = "xray.tun.fd"
	libVersion  = 40 // Library version, update here only
)

// CoreController represents a controller for managing Xray core instance lifecycle
type CoreController struct {
	udp             udpActivity
	CallbackHandler CoreCallbackHandler
	coreMutex       sync.Mutex
	cancelMu        sync.Mutex
	startCancel     context.CancelFunc
	cancelPending   bool
	hasStarted      bool
	instanceCancel  context.CancelFunc
	coreInstance    *core.Instance
	isRunning       atomic.Bool
}

// IsRunning reports whether the Xray core instance is currently active.
func (x *CoreController) IsRunning() bool {
	return x.isRunning.Load()
}

// CoreCallbackHandler defines interface for receiving callbacks and notifications from the core service
type CoreCallbackHandler interface {
	Startup() int
	Shutdown() int
	OnEmitStatus(int, string) int
}

// consoleLogWriter implements a log writer without datetime stamps
// as Android system already adds timestamps to each log line
type consoleLogWriter struct {
	logger *log.Logger // Standard logger
}

// setEnvVariable safely sets an environment variable and logs any errors encountered.
func setEnvVariable(key, value string) {
	if err := os.Setenv(key, value); err != nil {
		log.Printf("Failed to set environment variable %s: %v. Please check your configuration.", key, err)
	}
}

var (
	assetRootMu sync.RWMutex
	assetRoot   string
	gcTuneOnce  sync.Once
	tunFdMu     sync.Mutex
)

func recoverToError(err *error) {
	if r := recover(); r != nil {
		*err = fmt.Errorf("core panic: %v", r)
	}
}

func init() {
	// Install the process-wide hooks once, before any controllers or validators run.
	corefilesystem.NewFileReader = readAssetFile
	coreapplog.HandlerCreators[coreapplog.LogType_Console] = func(coreapplog.LogType, coreapplog.HandlerCreatorOptions) (corecommlog.Handler, error) {
		return corecommlog.NewLogger(createStdoutLogWriter()), nil
	}
}

func readAssetFile(path string) (io.ReadCloser, error) {
	cleanPath := filepath.Clean(path)
	assetRootMu.RLock()
	root := assetRoot
	assetRootMu.RUnlock()

	if root == "" {
		return nil, fmt.Errorf("asset directory is not configured")
	}
	if !isInsideDir(root, cleanPath) {
		return nil, fmt.Errorf("asset path outside allowed directory")
	}
	if _, err := os.Stat(cleanPath); os.IsNotExist(err) {
		if filepath.Dir(cleanPath) != root {
			return nil, err
		}
		return mobasset.Open(filepath.Base(cleanPath))
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	realPath, err := filepath.EvalSymlinks(cleanPath)
	if err != nil {
		return nil, err
	}
	if !isInsideDir(realRoot, realPath) {
		return nil, fmt.Errorf("asset path outside allowed directory")
	}
	return os.Open(realPath)
}

// isInsideDir reports whether target lies strictly inside base (never equal to base or escaping via ..).
func isInsideDir(base, target string) bool {
	rel, err := filepath.Rel(base, target)
	if err != nil || rel == "." || rel == ".." || filepath.IsAbs(rel) {
		return false
	}
	return !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// InitCoreEnv initializes environment variables and file system handlers for the core
// It sets up asset path, certificate path, XUDP base key and customizes the file reader
// to support Android asset system
func InitCoreEnv(envPath string, key string) {
	// Set asset/cert paths
	if len(envPath) > 0 {
		cleanRoot := filepath.Clean(envPath)
		setEnvVariable(coreAsset, cleanRoot)
		setEnvVariable(coreCert, cleanRoot)
		assetRootMu.Lock()
		assetRoot = cleanRoot
		assetRootMu.Unlock()
	}

	// Set XUDP encryption key
	if len(key) > 0 {
		setEnvVariable(xudpBaseKey, key)
	}

	// Keep mobile heap compact without risking GC thrashing from a hard memory limit.
	gcTuneOnce.Do(func() {
		if os.Getenv("GOGC") == "" {
			debug.SetGCPercent(50)
		}
	})
}

// NewCoreController initializes and returns a new CoreController instance
func NewCoreController(s CoreCallbackHandler) *CoreController {
	return &CoreController{
		CallbackHandler: s,
	}
}

// StartLoop initializes and starts the core processing loop
// Thread-safe method that configures and runs the Xray core with the provided configuration
// Returns immediately if the core is already running
func (x *CoreController) StartLoop(configContent string, tunFd int32) (err error) {
	defer recoverToError(&err)

	x.coreMutex.Lock()
	defer x.coreMutex.Unlock()
	defer func() {
		if r := recover(); r != nil {
			x.doShutdown()
			err = fmt.Errorf("core panic: %v", r)
		}
	}()

	if x.isRunning.Load() {
		log.Println("Core is already running")
		return nil
	}

	startCtx, startCancel := context.WithCancel(context.Background())
	x.cancelMu.Lock()
	if x.cancelPending {
		x.cancelPending = false
		x.cancelMu.Unlock()
		startCancel()
		return context.Canceled
	}
	x.hasStarted = true
	x.startCancel = startCancel
	x.cancelMu.Unlock()
	defer func() {
		x.cancelMu.Lock()
		x.startCancel = nil
		x.cancelPending = false
		x.cancelMu.Unlock()
		if err != nil || x.instanceCancel == nil {
			startCancel()
		}
	}()

	// Serialize TUN fd environment variable mutations and clear immediately after startup.
	tunFdMu.Lock()
	setEnvVariable(tunFdKey, strconv.Itoa(int(tunFd)))
	defer func() {
		_ = os.Unsetenv(tunFdKey)
		tunFdMu.Unlock()
	}()

	return x.doStartLoop(startCtx, startCancel, configContent)
}

// StopLoop safely stops the core processing loop and releases resources
// Thread-safe method that shuts down the core instance and triggers necessary callbacks
func (x *CoreController) StopLoop() error {
	return x.stopLoop(false)
}

// StopForSwitch is only for a user-selected location on the same Android VPN interface.
func (x *CoreController) StopForSwitch() error {
	return x.stopLoop(true)
}

func (x *CoreController) stopLoop(switching bool) (err error) {
	defer recoverToError(&err)

	// Cancel any in-flight or about-to-start StartLoop before waiting on coreMutex.
	// Holding cancelMu across startCancel() serializes with doStartLoop's check-and-clear.
	x.cancelMu.Lock()
	if x.startCancel != nil {
		x.startCancel()
		x.startCancel = nil
	} else if !x.hasStarted && !x.isRunning.Load() {
		x.cancelPending = true
	}
	x.cancelMu.Unlock()

	x.coreMutex.Lock()
	defer x.coreMutex.Unlock()

	if x.isRunning.Load() {
		if switching {
			x.prepareTunSwitch()
		}
		x.doShutdown()
		if x.CallbackHandler != nil {
			x.CallbackHandler.Shutdown()
			x.CallbackHandler.OnEmitStatus(0, "Core stopped")
		}
	}
	return nil
}

// ValidateConfig performs parsing and typed configuration building without starting any handlers
// or mutating process-wide environment variables.
func ValidateConfig(content string) (err error) {
	defer recoverToError(&err)

	_, err = buildMobileConfig(content)
	if err != nil {
		return fmt.Errorf("config error: %w", err)
	}
	return nil
}

func ValidateGeoData(relative string) (err error) {
	defer recoverToError(&err)

	ipRules, err := geodata.ParseIPRules([]string{"ext-ip:" + relative + "/geoip.dat:private"})
	if err != nil {
		return err
	}
	if _, err := geodata.IPReg.BuildIPMatcher(ipRules); err != nil {
		return err
	}
	domainRules, err := geodata.ParseDomainRules([]string{"ext-domain:" + relative + "/geosite.dat:cn"}, geodata.Domain_Substr)
	if err != nil {
		return err
	}
	_, err = geodata.DomainReg.BuildDomainMatcher(domainRules)
	return err
}

func ReloadGeoData() (err error) {
	defer recoverToError(&err)

	// The registries retain weak entries for closed cores and staged validation.
	runtime.GC()
	if err := geodata.DomainReg.Reload(); err != nil {
		return err
	}
	if err := geodata.IPReg.Reload(); err != nil {
		return err
	}
	debug.FreeOSMemory()
	return nil
}

// CheckVersionX returns the library and Xray versions
func CheckVersionX() string {
	return fmt.Sprintf("Lib v%d, Xray-core v%s", libVersion, core.Version())
}

// doShutdown shuts down the Xray instance and cleans up resources
func (x *CoreController) doShutdown() {
	if x.coreInstance != nil {
		if err := x.coreInstance.Close(); err != nil {
			log.Printf("core shutdown error: %v", err)
		}
		x.coreInstance = nil
	}
	if x.instanceCancel != nil {
		x.instanceCancel()
		x.instanceCancel = nil
	}
	x.isRunning.Store(false)
	debug.FreeOSMemory()
}

// doStartLoop sets up and starts the Xray core
func (x *CoreController) doStartLoop(startCtx context.Context, startCancel context.CancelFunc, configContent string) error {
	log.Println("initializing core...")
	if err := startCtx.Err(); err != nil {
		return fmt.Errorf("startup canceled: %w", err)
	}
	config, err := buildMobileConfig(configContent)
	if err != nil {
		return fmt.Errorf("config error: %w", err)
	}

	x.coreInstance, err = x.newMobileCore(startCtx, config)
	if err != nil {
		return fmt.Errorf("core init failed: %w", err)
	}
	x.instanceCancel = startCancel
	log.Println("starting core...")
	if err := x.coreInstance.Start(); err != nil {
		x.doShutdown()
		return fmt.Errorf("startup failed: %w", err)
	}
	// Atomically check cancellation and clear startCancel before marking running
	// so a concurrent StopLoop cannot race Startup() callbacks.
	x.cancelMu.Lock()
	canceled := startCtx.Err()
	if canceled == nil {
		x.startCancel = nil
	}
	x.cancelMu.Unlock()
	if canceled != nil {
		x.doShutdown()
		return fmt.Errorf("startup canceled: %w", canceled)
	}
	x.isRunning.Store(true)

	if x.CallbackHandler != nil {
		x.CallbackHandler.Startup()
		x.CallbackHandler.OnEmitStatus(0, "Started successfully, running")
	}

	log.Println("Starting core successfully")
	return nil
}

// Log writer implementation
func (w *consoleLogWriter) Write(s string) error {
	w.logger.Print(s)
	return nil
}

func (w *consoleLogWriter) Close() error {
	return nil
}

// createStdoutLogWriter creates a logger that won't print date/time stamps
func createStdoutLogWriter() corecommlog.WriterCreator {
	return func() corecommlog.Writer {
		return &consoleLogWriter{
			logger: log.New(os.Stdout, "", 0),
		}
	}
}
