package libv2ray

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	coreapplog "github.com/xtls/xray-core/app/log"
	"github.com/xtls/xray-core/common/geodata"
	corecommlog "github.com/xtls/xray-core/common/log"
	corefilesystem "github.com/xtls/xray-core/common/platform/filesystem"
	core "github.com/xtls/xray-core/core"
	coreserial "github.com/xtls/xray-core/infra/conf/serial"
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
	CallbackHandler CoreCallbackHandler
	coreMutex       sync.Mutex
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
	assetRootMu    sync.RWMutex
	assetRoot      string
	logHandlerOnce sync.Once
)

func init() {
	corefilesystem.SetFileReader(readAssetFile)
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
}

// NewCoreController initializes and returns a new CoreController instance
// Sets up the console log handler and associates it with the provided callback handler
func NewCoreController(s CoreCallbackHandler) *CoreController {
	logHandlerOnce.Do(func() {
		if err := coreapplog.RegisterHandlerCreator(
			coreapplog.LogType_Console,
			func(lt coreapplog.LogType, options coreapplog.HandlerCreatorOptions) (corecommlog.Handler, error) {
				return corecommlog.NewLogger(createStdoutLogWriter()), nil
			},
		); err != nil {
			log.Printf("Failed to register log handler: %v", err)
		}
	})

	return &CoreController{
		CallbackHandler: s,
	}
}

// StartLoop initializes and starts the core processing loop
// Thread-safe method that configures and runs the Xray core with the provided configuration
// Returns immediately if the core is already running
func (x *CoreController) StartLoop(configContent string, tunFd int32) (err error) {
	x.coreMutex.Lock()
	defer x.coreMutex.Unlock()

	if x.isRunning.Load() {
		log.Println("Core is already running")
		return nil
	}

	// Set TUN fd key, 0 means do not use TUN
	setEnvVariable(tunFdKey, strconv.Itoa(int(tunFd)))

	return x.doStartLoop(configContent)
}

// StopLoop safely stops the core processing loop and releases resources
// Thread-safe method that shuts down the core instance and triggers necessary callbacks
func (x *CoreController) StopLoop() error {
	x.coreMutex.Lock()
	defer x.coreMutex.Unlock()

	if x.isRunning.Load() {
		x.doShutdown()
		x.CallbackHandler.Shutdown()
		x.CallbackHandler.OnEmitStatus(0, "Core stopped")
	}
	return nil
}

// ValidateConfig performs parsing and typed configuration building without starting any handlers.
func ValidateConfig(content string) error {
	_, err := coreserial.LoadJSONConfig(strings.NewReader(content))
	if err != nil {
		return fmt.Errorf("config error: %w", err)
	}
	return nil
}

func ValidateGeoData(relative string) error {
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

func ReloadGeoData() error {
	// The registries retain weak entries for closed cores and staged validation.
	runtime.GC()
	if err := geodata.DomainReg.Reload(); err != nil {
		return err
	}
	return geodata.IPReg.Reload()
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
	x.isRunning.Store(false)
}

// doStartLoop sets up and starts the Xray core
func (x *CoreController) doStartLoop(configContent string) error {
	log.Println("initializing core...")
	config, err := coreserial.LoadJSONConfig(strings.NewReader(configContent))
	if err != nil {
		return fmt.Errorf("config error: %w", err)
	}

	x.coreInstance, err = core.New(config)
	if err != nil {
		return fmt.Errorf("core init failed: %w", err)
	}
	log.Println("starting core...")
	if err := x.coreInstance.Start(); err != nil {
		x.doShutdown()
		return fmt.Errorf("startup failed: %w", err)
	}
	x.isRunning.Store(true)

	x.CallbackHandler.Startup()
	x.CallbackHandler.OnEmitStatus(0, "Started successfully, running")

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
