package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"javboss/internal/api"
	"javboss/internal/cache"
	clientpkg "javboss/internal/client"
	"javboss/internal/common"
	"javboss/internal/common/logging"
	"javboss/internal/db"
	"javboss/internal/directory"
	"javboss/internal/jav/enrichment"
	"javboss/internal/jav/scrape"
	"javboss/internal/jav/translation"
	"javboss/internal/mpv"
	"javboss/internal/update"
	"javboss/internal/util"

	"javboss/internal/download"
	"javboss/internal/ffmpeg"
	"javboss/internal/jav/scrape/cover"
	"javboss/internal/video/preview"
	"javboss/internal/video/screenshot"
	"javboss/internal/video/stream"

	"github.com/gin-gonic/gin"
	"github.com/pelletier/go-toml/v2"
	"golang.org/x/term"
	"gopkg.in/natefinch/lumberjack.v2"
)

var buildMode = "development"

const (
	defaultDevelopmentPort = 17654
	defaultReleasePort     = 8655
	defaultStaticDir       = "web/dist"
)

func main() {
	if len(os.Args) == 3 && os.Args[1] == "--apply-update" {
		if err := update.RunHelper(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	os.Exit(run())
}

// Return the exit status only after deferred player, database and log cleanup.
func run() int {
	serverURLFlag := flag.String("server-url", "", "Remote JavBoss Server URL (enables Client mode)")
	serverPortFlag := flag.Int("port", 0, "Listening port (overrides config.toml)")
	flag.Parse()

	_ = os.Setenv("JAVBOSS_BUILD_MODE", buildMode)

	if buildMode == "release" && os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}

	baseDir, err := resolveBaseDir()
	if err != nil {
		fallback := log.New(os.Stderr, "", log.LstdFlags|log.Lmicroseconds)
		fallback.Printf("resolve base dir: %v", err)
		return 1
	}

	logger, closeLogs, err := buildLogger(baseDir)
	if err != nil {
		fallback := log.New(os.Stderr, "", log.LstdFlags|log.Lmicroseconds)
		fallback.Printf("init logger: %v", err)
		return 1
	}
	defer closeLogs()
	logging.SetLogger(logger)
	logging.SetColorEnabled(false)

	background, err := startReleaseInBackground(baseDir)
	if err != nil {
		logger.Printf("start background process: %v", err)
		return 1
	}
	if background {
		return 0
	}
	if buildMode == "release" && !common.ContainerMode() {
		lock, err := update.AcquireRuntimeLock(baseDir)
		if err != nil {
			if errors.Is(err, util.ErrLockHeld) {
				notifyAlreadyRunning("JavBoss 已在运行或更新中。")
				return 0
			}
			logger.Printf("acquire update runtime lock: %v", err)
			return 1
		}
		defer lock.Release()
	}

	bootstrapCfg, err := clientpkg.LoadBootstrapConfig(baseDir)
	if err != nil {
		logger.Printf("load bootstrap config: %v", err)
		return 1
	}
	portOverride, err := normalizePortOverride(*serverPortFlag)
	if err != nil {
		logger.Printf("resolve listening port: %v", err)
		return 1
	}
	serverURL := resolveClientServerURL(*serverURLFlag, bootstrapCfg.ServerURL)
	if shouldRunClientMode(serverURL) {
		defer mpv.Shutdown()
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		clientPort := configuredPortWithOverride(bootstrapCfg.Port, portOverride)
		if err := runClientMode(ctx, stop, baseDir, serverURL, clientPort, logger); err != nil {
			logger.Printf("run client mode: %v", err)
			return 1
		}
		return 0
	}

	cfg, err := common.LoadWithBaseDir(baseDir)
	if err != nil {
		logger.Printf("load config: %v", err)
		return 1
	}

	// Desktop releases own a single-instance lock; containers are managed by
	// their runtime and must not enter interactive duplicate-instance controls.
	if buildMode == "release" && !common.ContainerMode() {
		dataDir := filepath.Dir(cfg.DatabasePath)
		lockPath := filepath.Join(dataDir, "javboss.lock")
		lock, ok := acquireSingleInstanceLock(lockPath, logger)
		if !ok {
			return 0
		}
		defer releaseFileLock(lock, lockPath, false, logger)

		// If a pre-rename lock file is still present, honor it during migration and
		// clean it up on normal exit. Do not recreate it once it has been removed.
		legacyLockPath := filepath.Join(dataDir, "pornboss.lock")
		legacyLock, ok := acquireExistingSingleInstanceLock(legacyLockPath, logger)
		if !ok {
			return 0
		}
		if legacyLock != nil {
			defer releaseFileLock(legacyLock, legacyLockPath, true, logger)
		}
	}

	if err := common.MigrateLegacyDatabase(cfg); err != nil {
		logger.Printf("migrate legacy database: %v", err)
		return 1
	}

	database, err := db.Open(cfg.DatabasePath)
	if err != nil {
		logger.Printf("open database: %v", err)
		return 1
	}
	sqlDB, err := database.DB()
	if err != nil {
		logger.Printf("database handle: %v", err)
		return 1
	}
	defer sqlDB.Close()
	store := db.NewStore(database)
	db.SetDefault(store)
	// Flush final playback checkpoints before releasing the config provider and database.
	defer func() {
		mpv.Shutdown()
		mpv.SetPlayerConfigProvider(nil)
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	mpv.SetPlayerConfigProvider(func() (map[string]string, error) { return store.ListConfig(context.Background()) })
	passwordResetPath := filepath.Join(filepath.Dir(cfg.DatabasePath), api.PasswordResetFilename)
	passwordResetApplied, err := api.ApplyPasswordResetFile(ctx, passwordResetPath)
	if err != nil {
		logger.Printf("apply password reset file: %v", err)
		return 1
	}
	if passwordResetApplied {
		logger.Printf("password reset applied; all existing sessions were revoked")
	}
	runtimeCfg := applyRuntimeConfig(ctx)
	update.Init(ctx, update.Options{BaseDir: baseDir, DatabasePath: cfg.DatabasePath,
		Version: common.Version, Release: buildMode == "release", Container: common.ContainerMode(), Stop: stop})
	allowLANAccess := configBool(runtimeCfg["allow_lan_access"]) && !common.ContainerMode()

	if dirs, err := store.ListDirectories(ctx); err == nil {
		for _, dir := range dirs {
			if err := directory.RefreshDirectoryAvailability(ctx, store, dir); err != nil {
				logger.Printf("check directory on startup failed id=%d path=%s err=%v", dir.ID, dir.Path, err)
			}
		}
		logger.Printf("directories configured: %d (启动时不自动扫描)", len(dirs))
	} else {
		logger.Printf("list directories on startup failed: %v", err)
	}

	common.SetConfig(cfg)
	dataDir := filepath.Dir(cfg.DatabasePath)
	ffmpeg.Init(ctx, baseDir)

	directory.Init(ctx, cfg.JavCoverDir)
	translation.Init(ctx)
	defer func() {
		stop()
		translation.WaitBatches()
	}()

	javCache, err := cache.OpenSQLiteKV(filepath.Join(dataDir, "cache", "jav_cache.db"))
	if err != nil {
		logger.Printf("open jav lookup cache failed, continue without cache: %v", err)
	} else {
		defer javCache.Close()
		scrape.SetCache(javCache)
		javCache.StartCleaner(ctx, 24*time.Hour)
	}

	screenshot.Start(ctx, dataDir)
	preview.Start(ctx, filepath.Join(dataDir, "cache", "previews"))
	cover.Start(ctx, cfg.JavCoverDir)
	stream.Start(ctx, filepath.Join(dataDir, "cache", "streams"))
	go func() {
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()

		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			directory.StartAutomaticDirectoryScanScheduler(ctx, 30*time.Second)
			download.Start(ctx)
			enrichment.StartCensoredStudioEnrichment(ctx, time.Minute)
			enrichment.StartCensoredSeriesEnrichment(ctx, time.Minute)
			enrichment.StartCensoredIdolEnrichment(ctx, time.Minute)
			enrichment.StartUncensoredStudioEnrichment(ctx, time.Minute)
			enrichment.StartUncensoredSeriesEnrichment(ctx, time.Minute)
			enrichment.StartUncensoredIdolEnrichment(ctx, time.Minute)
			enrichment.StartIdolProfileEnrichment(ctx, time.Minute)
			enrichment.StartIdolAvatarEnrichment(ctx, filepath.Join(dataDir, "avatars"), time.Minute)
		}
	}()

	authService, err := api.NewAuthServiceForInstance(ctx, baseDir)
	if err != nil {
		logger.Printf("initialize authentication: %v", err)
		return 1
	}

	listenAddr, err := serverListenAddr(baseDir, allowLANAccess, portOverride)
	if err != nil {
		logger.Printf("resolve listen address: %v", err)
		return 1
	}
	listener, err := net.Listen("tcp", listenAddr)
	if err != nil {
		logger.Printf("listen on %s: %v", listenAddr, err)
		return 1
	}
	defer listener.Close()
	router := api.NewRouter(resolveStaticDir(defaultStaticDir), authService)

	srv := &http.Server{
		Addr:         listenAddr,
		Handler:      router,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	actualPort := listener.Addr().(*net.TCPAddr).Port
	displayURL := fmt.Sprintf("http://localhost:%d", actualPort)
	logger.Printf("server listening on %s", listener.Addr().String())
	update.AcknowledgeStartup(ctx, baseDir, common.Version)
	if err := serveWithReleaseControls(ctx, stop, displayURL, "", logger, func() error {
		return api.ServeHTTP(ctx, srv, listener, allowLANAccess, !common.ContainerMode())
	}); err != nil {
		logger.Printf("server error: %v", err)
		return 1
	}
	return 0
}

func shouldRunClientMode(serverURL string) bool {
	return strings.TrimSpace(serverURL) != ""
}

func resolveClientServerURL(flagValue, configuredValue string) string {
	if value := strings.TrimSpace(flagValue); value != "" {
		return value
	}
	return strings.TrimSpace(configuredValue)
}

func runClientMode(ctx context.Context, stop context.CancelFunc, baseDir, serverURL string, configuredPort int, logger *log.Logger) error {
	update.Init(ctx, update.Options{BaseDir: baseDir, Version: common.Version,
		Release: buildMode == "release", Container: common.ContainerMode(), Stop: stop})
	port := configuredPort
	if port == 0 {
		if buildMode == "release" && !common.ContainerMode() {
			port = defaultReleasePort
		} else {
			port = defaultDevelopmentPort
		}
	}
	if port < 1 || port > 65535 {
		return fmt.Errorf("invalid client port %d", port)
	}
	listenAddr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	localURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	normalizedServerURL, err := clientpkg.NormalizeServerURL(serverURL)
	if err != nil {
		return fmt.Errorf("invalid configured remote server: %w", err)
	}
	serverURL = normalizedServerURL
	clientHandler, err := clientpkg.New(clientpkg.Options{
		BaseDir:      baseDir,
		LocalBaseURL: localURL,
		RemoteURL:    serverURL,
	})
	if err != nil {
		return err
	}
	defer clientHandler.Close()

	srv := &http.Server{
		Addr:              listenAddr,
		Handler:           clientHandler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	listener, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", listenAddr, err)
	}
	defer listener.Close()
	displayURL := fmt.Sprintf("http://localhost:%d", port)
	logger.Printf("client mode listening on %s, remote server %s", listenAddr, strings.TrimSpace(serverURL))
	update.AcknowledgeStartup(ctx, baseDir, common.Version)
	if err := serveWithReleaseControls(ctx, stop, displayURL, serverURL, logger, func() error {
		return api.ServeHTTP(ctx, srv, listener, false, false)
	}); err != nil {
		return fmt.Errorf("client server: %w", err)
	}
	return nil
}

func applyRuntimeConfig(ctx context.Context) map[string]string {
	cfg, err := db.Default().ListConfig(ctx)
	if err != nil {
		logging.Error("load runtime config failed: %v", err)
		return nil
	}
	util.SetProxySettings(cfg["proxy_mode"], cfg["proxy_host"], cfg["proxy_port"])
	scrape.ApplyProviderBaseURLConfig(cfg)
	return cfg
}

func buildLogger(baseDir string) (*log.Logger, func(), error) {
	// Container logs belong to the runtime, even for release builds.
	if common.ContainerMode() || gin.Mode() != gin.ReleaseMode {
		logger := log.New(os.Stdout, "", log.LstdFlags|log.Lmicroseconds)
		return logger, func() {}, nil
	}

	logsDir := filepath.Join(baseDir, "logs")
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		return nil, nil, fmt.Errorf("create logs dir: %w", err)
	}

	rotator := &lumberjack.Logger{
		Filename:   filepath.Join(logsDir, "javboss.log"),
		MaxSize:    20, // megabytes
		MaxBackups: 7,
		MaxAge:     14, // days
		Compress:   true,
		LocalTime:  true,
	}

	logger := log.New(rotator, "", log.LstdFlags|log.Lmicroseconds)
	return logger, func() { _ = rotator.Close() }, nil
}

func configuredListenAddr(port int, allowLANAccess bool, containerMode bool) string {
	host := "127.0.0.1"
	if allowLANAccess || containerMode {
		host = "0.0.0.0"
	}
	return net.JoinHostPort(host, strconv.Itoa(port))
}

func serverListenAddr(baseDir string, allowLANAccess bool, portOverride int) (string, error) {
	if common.ContainerMode() {
		port := configuredPortWithOverride(defaultDevelopmentPort, portOverride)
		return configuredListenAddr(port, false, true), nil
	}
	if buildMode == "release" {
		return releaseListenAddr(baseDir, allowLANAccess, portOverride)
	}
	port := configuredPortWithOverride(defaultDevelopmentPort, portOverride)
	return configuredListenAddr(port, allowLANAccess, false), nil
}

func normalizePortOverride(value int) (int, error) {
	if value == 0 {
		return 0, nil
	}
	if value < 1 || value > 65535 {
		return 0, fmt.Errorf("invalid port %d", value)
	}
	return value, nil
}

func configuredPortWithOverride(configured, override int) int {
	if override > 0 {
		return override
	}
	return configured
}

func releaseListenAddr(baseDir string, allowLANAccess bool, portOverride int) (string, error) {
	if portOverride > 0 {
		return configuredListenAddr(portOverride, allowLANAccess, false), nil
	}
	port, configured, err := releaseConfigPort(baseDir)
	if err != nil {
		return "", err
	}
	if configured {
		return configuredListenAddr(port, allowLANAccess, false), nil
	}

	return configuredListenAddr(defaultReleasePort, allowLANAccess, false), nil
}

func configBool(raw string) bool {
	value, err := strconv.ParseBool(raw)
	return err == nil && value
}

func releaseConfigPort(baseDir string) (int, bool, error) {
	if baseDir == "" {
		return 0, false, nil
	}
	data, err := os.ReadFile(filepath.Join(baseDir, "config.toml"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, false, nil
		}
		return 0, false, fmt.Errorf("read config: %w", err)
	}

	var cfg struct {
		Port int `toml:"port"`
	}
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return 0, false, fmt.Errorf("parse config TOML: %w", err)
	}
	if cfg.Port == 0 {
		return 0, false, nil
	}
	if cfg.Port < 1 || cfg.Port > 65535 {
		return 0, false, fmt.Errorf("invalid config port %d", cfg.Port)
	}
	return cfg.Port, true, nil
}

func printReleaseStartupHint(url string) {
	if util.SystemPrefersChinese() {
		fmt.Printf("JavBoss 启动成功，浏览器访问地址：%s\n", url)
		fmt.Println("按 1 打开新页面，按 2 或者关闭此窗口退出应用。")
		return
	}
	fmt.Printf("JavBoss started successfully. Browser URL: %s\n", url)
	fmt.Println("Press 1 to open a new page. Press 2 or close this window to exit the app.")
}

func printReleaseClientStartupHint(localURL, serverURL string) {
	fmt.Print(releaseClientStartupHint(localURL, serverURL, util.SystemPrefersChinese()))
}

func releaseClientStartupHint(localURL, serverURL string, chinese bool) string {
	remote := strings.TrimSpace(serverURL)
	if chinese {
		return fmt.Sprintf(
			"JavBoss 已通过 Client 模式启动，访问地址：%s\n远程 Server 地址：%s\n按 1 打开新页面，按 2 或者关闭此窗口退出应用。\n",
			localURL,
			remote,
		)
	}
	return fmt.Sprintf(
		"JavBoss started in Client mode. URL: %s\nRemote Server: %s\nPress 1 to open a new page. Press 2 or close this window to exit the app.\n",
		localURL,
		remote,
	)
}

func startReleaseKeyboardControls(ctx context.Context, cancel context.CancelFunc, url string, logger *log.Logger) {
	fd := int(os.Stdin.Fd())
	restoreTerminal := func() {}
	var restoreOnce sync.Once
	if term.IsTerminal(fd) {
		oldState, err := term.MakeRaw(fd)
		if err != nil {
			logger.Printf("enable release keyboard controls raw mode failed: %v", err)
		} else {
			restoreTerminal = func() {
				if err := term.Restore(fd, oldState); err != nil {
					logger.Printf("restore terminal failed: %v", err)
				}
			}
			go func() {
				<-ctx.Done()
				restoreOnce.Do(restoreTerminal)
			}()
		}
	}

	go func() {
		defer restoreOnce.Do(restoreTerminal)
		reader := bufio.NewReader(os.Stdin)
		for {
			b, err := reader.ReadByte()
			if err != nil {
				if ctx.Err() == nil && !errors.Is(err, io.EOF) {
					logger.Printf("release keyboard controls stopped: %v", err)
				}
				return
			}
			switch b {
			case '1':
				if err := util.OpenFile(url); err != nil {
					logger.Printf("open browser from keyboard control failed: %v", err)
				}
			case '2', 3:
				cancel()
				return
			case '\r', '\n':
			default:
			}
		}
	}()
}

func resolveBaseDir() (string, error) {
	// Containers keep data relative to their configured working directory.
	if buildMode == "release" && !common.ContainerMode() {
		execPath, err := os.Executable()
		if err != nil {
			return "", fmt.Errorf("resolve executable directory: %w", err)
		}
		return filepath.Dir(execPath), nil
	}
	if wd, err := os.Getwd(); err == nil {
		return wd, nil
	}
	if execPath, err := os.Executable(); err == nil {
		return filepath.Dir(execPath), nil
	}
	return "", fmt.Errorf("unable to resolve base directory")
}

func resolveStaticDir(staticDir string) string {
	if staticDir == "" {
		return ""
	}
	if fi, err := os.Stat(staticDir); err == nil && fi.IsDir() {
		return staticDir
	}
	if filepath.IsAbs(staticDir) {
		return staticDir
	}
	execPath, err := os.Executable()
	if err != nil {
		return staticDir
	}
	execDir := filepath.Dir(execPath)
	candidate := filepath.Join(execDir, staticDir)
	if fi, err := os.Stat(candidate); err == nil && fi.IsDir() {
		return candidate
	}
	return staticDir
}

func waitForUserExit() {
	fmt.Println("请手动关闭此窗口，或按回车键退出。")
	reader := bufio.NewReader(os.Stdin)
	if _, err := reader.ReadString('\n'); err != nil {
		select {}
	}
}

func acquireSingleInstanceLock(path string, logger *log.Logger) (*util.FileLock, bool) {
	lock, err := util.AcquireFileLock(path)
	if err != nil {
		if errors.Is(err, util.ErrLockHeld) {
			notifyAlreadyRunning("JavBoss 已在运行，无法重复启动。")
			return nil, false
		}
		logger.Fatalf("acquire lock %s: %v", path, err)
	}
	return lock, true
}

func acquireExistingSingleInstanceLock(path string, logger *log.Logger) (*util.FileLock, bool) {
	lock, err := util.AcquireExistingFileLock(path)
	if err != nil {
		if errors.Is(err, util.ErrLockMissing) {
			return nil, true
		}
		if errors.Is(err, util.ErrLockHeld) {
			notifyAlreadyRunning("PornBoss 已在运行，无法重复启动。")
			return nil, false
		}
		logger.Fatalf("acquire lock %s: %v", path, err)
	}
	return lock, true
}

func releaseFileLock(lock *util.FileLock, path string, removeOnRelease bool, logger *log.Logger) {
	if err := lock.Release(); err != nil {
		logger.Printf("release lock failed: %v", err)
	}
	if removeOnRelease {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			logger.Printf("remove legacy lock failed: %v", err)
		}
	}
}
