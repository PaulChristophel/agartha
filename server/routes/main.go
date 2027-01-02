package routes

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/PaulChristophel/agartha/server/saltaccess"
	"github.com/PaulChristophel/agartha/server/secretstores"
	"github.com/PaulChristophel/agartha/server/upkeep"
	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/PaulChristophel/agartha/server/api/v1/admin"
	"github.com/PaulChristophel/agartha/server/api/v1/alerts"
	"github.com/PaulChristophel/agartha/server/api/v1/auditLog"
	changelogAPI "github.com/PaulChristophel/agartha/server/api/v1/changelog"
	"github.com/PaulChristophel/agartha/server/api/v1/conformity"
	"github.com/PaulChristophel/agartha/server/api/v1/credentials"
	"github.com/PaulChristophel/agartha/server/api/v1/dashboard"
	"github.com/PaulChristophel/agartha/server/api/v1/freezes"
	"github.com/PaulChristophel/agartha/server/api/v1/highState"
	"github.com/PaulChristophel/agartha/server/api/v1/inventories"
	"github.com/PaulChristophel/agartha/server/api/v1/jid"
	"github.com/PaulChristophel/agartha/server/api/v1/jobs"
	"github.com/PaulChristophel/agartha/server/api/v1/netapi"
	"github.com/PaulChristophel/agartha/server/api/v1/playbooks"
	"github.com/PaulChristophel/agartha/server/api/v1/preferences"
	"github.com/PaulChristophel/agartha/server/api/v1/runs"
	"github.com/PaulChristophel/agartha/server/api/v1/saltCache"
	"github.com/PaulChristophel/agartha/server/api/v1/saltEvent"
	"github.com/PaulChristophel/agartha/server/api/v1/saltEvent/live"
	"github.com/PaulChristophel/agartha/server/api/v1/saltKeys"
	"github.com/PaulChristophel/agartha/server/api/v1/saltMinion"
	"github.com/PaulChristophel/agartha/server/api/v1/saltReturn"
	"github.com/PaulChristophel/agartha/server/api/v1/saltTrees"
	"github.com/PaulChristophel/agartha/server/api/v1/savedFilters"
	"github.com/PaulChristophel/agartha/server/api/v1/savedJobs"
	"github.com/PaulChristophel/agartha/server/api/v1/schedules"
	"github.com/PaulChristophel/agartha/server/api/v1/secure/authUser"
	"github.com/PaulChristophel/agartha/server/api/v1/secure/userSettings"
	"github.com/PaulChristophel/agartha/server/api/v1/teams"
	"github.com/PaulChristophel/agartha/server/api/v1/tokens"
	"github.com/PaulChristophel/agartha/server/api/v1/transfer"
	"github.com/PaulChristophel/agartha/server/api/v1/validate"

	v2SaltCache "github.com/PaulChristophel/agartha/server/api/v2/saltCache"

	// saltCachev2 "github.com/PaulChristophel/agartha/server/api/v2/saltCache"
	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/auth"
	"github.com/PaulChristophel/agartha/server/changelog"
	"github.com/PaulChristophel/agartha/server/config"
	storedcredentials "github.com/PaulChristophel/agartha/server/credentials"
	"github.com/PaulChristophel/agartha/server/db"
	docsV1 "github.com/PaulChristophel/agartha/server/docs/v1"
	"github.com/PaulChristophel/agartha/server/forward"
	"github.com/PaulChristophel/agartha/server/gitreport"
	"github.com/PaulChristophel/agartha/server/gitsource"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/metrics"
	"github.com/PaulChristophel/agartha/server/middleware"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/notify"
	"github.com/PaulChristophel/agartha/server/overrides"
	jobruns "github.com/PaulChristophel/agartha/server/runs"
	"github.com/PaulChristophel/agartha/server/saltapi"
	"github.com/PaulChristophel/agartha/server/saltlogin"
	gormsessions "github.com/gin-contrib/sessions/gorm"
	swaggerfiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

var (
	router          *gin.Engine
	saltDBTables    config.SaltDBTables
	options         config.HTTPOptions
	ldapOptions     config.LDAPOptions
	casOptions      config.CASOptions
	oidcOptions     config.OIDCOptions
	singleLogout    bool
	saltOptions     config.SaltOptions
	playbookOptions config.PlaybookOptions
	authMethods     []string
	forwardOptions  config.ForwardOptions
	credentialBox   *storedcredentials.Box
	runService      *jobruns.Service
	playbookSyncer  *playbooks.Syncer
	inventorySyncer *inventories.Syncer
	upkeepService   *upkeep.Service
	updateChecker   *changelog.Checker
	changelogMD     []byte
	log             *zap.Logger
)

// settingsInterval is how often each server looks for settings that superusers changed on
// another server.
const settingsInterval = 30 * time.Second

// permissionsAge is how old the Salt permissions of a service account may be when it uses a token for
// chosen actions.
const permissionsAge = 15 * time.Minute

// Router serves Agartha. changes is the CHANGELOG.md that was built in.
func Router(frontend embed.FS, changes []byte, agarthaOptions config.Config) error {
	changelogMD = changes
	options = agarthaOptions.HTTP
	ldapOptions = agarthaOptions.LDAP
	casOptions = agarthaOptions.CAS
	oidcOptions = agarthaOptions.OIDC
	singleLogout = agarthaOptions.Auth.SingleLogout
	saltOptions = agarthaOptions.Salt
	playbookOptions = agarthaOptions.Playbooks
	saltDBTables = agarthaOptions.DB.Tables
	forwardOptions = agarthaOptions.Forward
	credentialBox = storedcredentials.NewBox(agarthaOptions.Credentials.KeyBytes(), agarthaOptions.Credentials.DeliveryKeyBytes())
	credentialBox.AcceptOld(agarthaOptions.Credentials.OldKeyBytes())
	credentialBox.Connect(secretstores.New(agarthaOptions.Credentials.StoreHosts))
	var err error
	authMethods, err = agarthaOptions.EffectiveAuthMethods()
	if err != nil {
		return err
	}

	docsV1.SwaggerInfo.BasePath = "/"

	// If this is a pre-release, always run in debug mode
	isPre := Version == "" || strings.Contains(Version, "-")
	mode := gin.ReleaseMode
	if os.Getenv("GIN_MODE") == "debug" || isPre {
		mode = gin.DebugMode
	}

	gin.SetMode(mode)
	router = gin.New()
	log, err = logger.InitLogger(mode)
	if err != nil {
		return err
	}
	defer func() {
		if err := log.Sync(); err != nil {
			log.Error("Failed to sync logger", zap.Error(err))
		}
	}()

	trustedProxies := options.TrustedProxies
	if len(trustedProxies) == 0 {
		trustedProxies = nil
	}
	if err := router.SetTrustedProxies(trustedProxies); err != nil {
		return fmt.Errorf("configure trusted proxies: %w", err)
	}

	router.Use(securityHeaders(), gin.LoggerWithConfig(gin.LoggerConfig{
		Formatter: func(param gin.LogFormatterParams) string {
			log.Info("request",
				zap.String("client_ip", param.ClientIP),
				zap.String("method", param.Method),
				zap.String("path", loggedPath(param)),
				zap.Int("status", param.StatusCode),
				zap.String("latency", param.Latency.String()),
				zap.String("user-agent", param.Request.UserAgent()),
			)
			return ""
		},
	}), recovery(), refuseNull())

	router.UseRawPath = true
	router.UnescapePathValues = false

	// This is the server backend API
	store := gormsessions.NewStore(db.DB, true, []byte(options.Secret))
	store.Options(sessions.Options{
		Path:     "/",
		MaxAge:   int((8 * time.Hour).Seconds()),
		HttpOnly: true,
		Secure:   options.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	router.Use(sessions.Sessions("agarthaAuthSession", store))
	// Stops after the server, so that the last requests are forwarded too.
	defer forward.Start(forwardOptions, logger.GetLogger()).Stop()
	// First, because what comes next may fail without the tables that it needs.
	checkSchema(context.Background(), db.DB, logger.GetLogger())
	// Superusers can change some settings on the administration page. They take effect before the
	// routes start, and later while Agartha runs.
	settingsContext, stopSettings := context.WithCancel(context.Background())
	defer stopSettings()
	if err := overrides.Start(settingsContext, db.DB, settingsInterval, logger.GetLogger()); err != nil {
		return err
	}
	addServerRoutes(router)
	addStaticRoutes(router, frontend)

	addr := fmt.Sprintf("%s:%d", options.Host, options.Port)
	srv := newHTTPServer(addr, router, options)

	// TLS support (server cert/key). Put full chain (server + intermediates) in the cert PEM file.
	if options.TLSCertFile != "" && options.TLSKeyFile != "" {
		tlsCfg := &tls.Config{
			MinVersion: tls.VersionTLS12,
		}

		// Optional mTLS: verify client certs against a provided CA bundle (PEM).
		if options.TLSClientCAFile != "" {
			caPEM, readErr := os.ReadFile(options.TLSClientCAFile)
			if readErr != nil {
				log.Error("Failed to read TLS client CA file", zap.Error(readErr))
				return readErr
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(caPEM) {
				return fmt.Errorf("failed to parse TLS client CA PEM: %s", options.TLSClientCAFile)
			}
			tlsCfg.ClientCAs = pool
			tlsCfg.ClientAuth = tls.VerifyClientCertIfGiven
		}

		srv.TLSConfig = tlsCfg
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	background, stopBackground := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		var services sync.WaitGroup
		services.Go(func() { playbookSyncer.Run(background) })
		services.Go(func() { inventorySyncer.Run(background) })
		services.Go(func() { upkeepService.Run(background) })
		services.Go(func() { checkCredentials(background, db.DB, credentialBox, logger.GetLogger()) })
		services.Go(func() { updateChecker.Run(background) })
		runService.Run(background)
		services.Wait()
	}()
	err = serveHTTP(ctx, srv, options)
	stopBackground()
	<-done
	return err
}

// checkSchema logs if the database has to be updated. Agartha starts anyway, because most of it may work.
func checkSchema(ctx context.Context, database *gorm.DB, log *zap.Logger) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	state, err := db.CheckSchema(ctx, database)
	if err != nil {
		log.Error("Failed to check whether the database fits this version of Agartha", zap.Error(err))
		return
	}
	if state.Dirty {
		log.Error(`A database migration stopped halfway. Fix the database, then run "agartha migrate" again`, zap.Int("migration", state.Migration))
	}
	if state.Outdated() {
		log.Error(`The database is too old for this version of Agartha, so parts of it will fail. Run "agartha migrate" with this version`,
			zap.Int("migration", state.Migration), zap.Int("needed", state.Needed), zap.Strings("missing", state.Missing))
	}
}

// checkCredentials logs once whether the keys fit the stored credentials and second factors: after a restore, or while
// credentials.key is being changed.
func checkCredentials(ctx context.Context, database *gorm.DB, box *storedcredentials.Box, log *zap.Logger) {
	if box == nil {
		return
	}
	report, err := box.Inspect(ctx, database)
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			log.Error("Failed to check whether the stored credentials and second factors can be decrypted", zap.Error(err))
		}
		return
	}
	if len(report.Unreadable) > 0 {
		log.Warn("Some stored credentials or second factors can't be decrypted. The configuration needs the credentials.key that they were encrypted with, as credentials.old_key if there is a new one",
			zap.Stringers("secrets", report.Unreadable))
	}
	if report.Old > 0 {
		log.Warn(`Some stored credentials or second factors still need credentials.old_key. Run "agartha reencrypt" once all servers have the new credentials.key`, zap.Int("secrets", report.Old))
	}
	if report.OldKeyDone() {
		log.Info("The database doesn't need credentials.old_key any more. Backups from before still do")
	}
}

func newHTTPServer(addr string, handler http.Handler, options config.HTTPOptions) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadTimeout:       options.ReadTimeout,
		ReadHeaderTimeout: options.ReadHeaderTimeout,
		WriteTimeout:      options.WriteTimeout,
		IdleTimeout:       options.IdleTimeout,
	}
}

func serveHTTP(ctx context.Context, srv *http.Server, options config.HTTPOptions) error {
	listener, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", srv.Addr, err)
	}
	defer func() { _ = listener.Close() }()
	return serveHTTPListener(ctx, srv, listener, options)
}

func serveHTTPListener(ctx context.Context, srv *http.Server, listener net.Listener, options config.HTTPOptions) error {
	serveErr := make(chan error, 1)
	go func() {
		if options.TLSCertFile != "" && options.TLSKeyFile != "" {
			serveErr <- srv.ServeTLS(listener, options.TLSCertFile, options.TLSKeyFile)
			return
		}
		serveErr <- srv.Serve(listener)
	}()

	select {
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("serve HTTP: %w", err)
	case <-ctx.Done():
		log.Info("Shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), options.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("gracefully shut down HTTP server: %w", err)
	}
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve HTTP during shutdown: %w", err)
	}
	log.Info("HTTP server stopped")
	return nil
}

func addServerRoutes(router *gin.Engine) {
	rootRoute := router.Group("/")
	AddPingRoutes(rootRoute)
	AddVersionRoutes(rootRoute)

	authRoute := router.Group("/auth", audit.Log(db.DB))
	auth.SetOptions([]byte(options.Secret), authMethods, ldapOptions, casOptions, options.CookieSecure)
	auth.SetSSOOptions(oidcOptions, singleLogout)
	auth.SetSignInLimit(config.Current().Auth.MaxFailedSignIns, len(options.TrustedProxies) > 0)
	config.Subscribe(func(c config.Config) { auth.SetMaxFailedSignIns(c.Auth.MaxFailedSignIns) })
	auth.SetTwoFactor(credentialBox)
	auth.AddRoutes(authRoute, router.Group("", audit.Log(db.DB)))
	auth.AddSessionRoutes(authRoute.Group(
		"",
		middleware.AuthRequired([]byte(options.Secret)),
		middleware.ActiveUserRequired(db.DB),
	))

	saltClient := saltapi.New(saltOptions)
	grpV1 := router.Group(
		"/api/v1",
		middleware.APITokenAuth(db.DB, func() int { return config.Current().APITokens.MaxDays }),
		middleware.AuthRequired([]byte(options.Secret)),
		middleware.ActiveUserRequired(db.DB),
		audit.Log(db.DB),
		middleware.RefreshTokenPermissions(func(ctx context.Context, user model.AuthUser) error {
			return saltlogin.RefreshPermissions(ctx, db.DB, saltClient, user, permissionsAge)
		}),
	)
	auditLog.AddRoutes(grpV1, db.DB)
	preferences.AddRoutes(grpV1, db.DB)
	tokens.AddRoutes(grpV1, db.DB, func() config.APITokenOptions { return config.Current().APITokens })
	teams.AddRoutes(grpV1, db.DB)
	freezes.AddRoutes(grpV1, db.DB)
	admin.AddRoutes(grpV1, db.DB, saltOptions, saltDBTables)
	credentials.AddRoutes(grpV1, db.DB, credentialBox)
	netapi.Handler(grpV1, saltOptions, db.DB)
	saltOperational := grpV1.Group("", middleware.SaltPermissionForMethodRequired(db.DB))
	saltaccess.AddRoutes(saltOperational.Group("", middleware.SaltMasterCommands(db.DB)))
	conformity.AddRoutes(saltOperational)
	jid.SetOptions(saltDBTables)
	jid.AddRoutes(saltOperational)
	jobs.AddRoutes(saltOperational, db.DB, saltDBTables)
	saltCache.SetOptions(saltDBTables)
	saltCache.AddRoutes(saltOperational)
	saltKeys.SetOptions(saltDBTables)
	saltKeys.AddRoutes(grpV1, db.DB)
	saltMinion.AddRoutes(saltOperational)
	saltEvent.SetOptions(saltDBTables)
	saltEvent.AddRoutes(saltOperational)
	highState.AddRoutes(saltOperational)
	saltReturn.SetOptions(saltDBTables)
	saltReturn.AddRoutes(saltOperational)
	dashboard.SetOptions(saltDBTables)
	dashboard.AddRoutes(grpV1, db.DB)
	notifier := notify.Follow(func() config.NotificationOptions { return config.Current().Notifications })
	savedJobs.AddRoutes(saltOperational, db.DB, notifier)
	savedFilters.AddRoutes(saltOperational, db.DB)
	follower := &gitsource.Follower{
		Database: db.DB, Client: gitsource.NewClient(gitsource.NewHosts(playbookOptions.ImportHosts)), Box: credentialBox,
		Every: playbookOptions.SyncInterval, Log: logger.GetLogger(),
	}
	transfer.AddRoutes(saltOperational.Group("", middleware.SaltMasterCommands(db.DB)), db.DB, notifier)
	runService = jobruns.New(db.DB, saltDBTables, saltOptions, notifier, logger.GetLogger(), credentialBox)
	upkeepService = &upkeep.Service{Database: db.DB, Tables: saltDBTables, Notifier: notifier, Options: config.Current, Log: logger.GetLogger()}
	metrics.AddRoute(rootRoute, db.DB, upkeepService, config.Current().Metrics.Token, logger.GetLogger())
	live.AddRoutes(saltOperational.Group("", saltaccess.RequireFull, saltaccess.RequireAllPillar), db.DB, saltDBTables.SaltEvents, runService.Stopping(), logger.GetLogger())
	alerts.AddRoutes(saltOperational, db.DB, upkeepService)
	runService.Reporter = gitreport.New(db.DB, credentialBox, gitsource.NewHosts(playbookOptions.ImportHosts))
	runService.GalaxyServer = func() string { return config.Current().Playbooks.GalaxyServer }
	inventorySyncer = &inventories.Syncer{Follower: follower, Runs: runService}
	inventories.AddRoutes(saltOperational.Group("", middleware.SaltMasterCommands(db.DB)), db.DB, inventorySyncer)
	runs.AddRoutes(saltOperational.Group("", middleware.SaltMasterCommands(db.DB)), db.DB, runService)
	schedules.AddRoutes(saltOperational, db.DB, runService, notifier, []byte(options.Secret))
	schedules.AddWebhookRoute(rootRoute, db.DB, runService, []byte(options.Secret))
	playbookSyncer = playbooks.NewSyncer(follower)
	playbooks.AddRoutes(saltOperational, db.DB, playbookSyncer, func() string { return config.Current().Playbooks.PipIndex })
	saltTrees.AddRoutes(saltOperational.Group("", middleware.SaltMasterCommands(db.DB)), db.DB, saltClient,
		func() []string { return config.Current().Salt.StateEnvironments })
	validate.AddRoutes(grpV1)
	updateChecks := func() bool { return config.Current().Updates.Check }
	updateChecker = &changelog.Checker{
		Running: Version, Enabled: updateChecks, Log: logger.GetLogger(),
		Client: &http.Client{Transport: http.DefaultTransport},
	}
	changelogAPI.AddRoutes(grpV1, changelogMD, Version, updateChecker, updateChecks)

	grpV1secure := grpV1.Group("/secure", middleware.UniqueAuthRequired())
	authUser.AddRoutes(grpV1secure)
	userSettings.AddRoutes(grpV1secure)

	grpV2 := router.Group(
		"/api/v2",
		middleware.AuthRequired([]byte(options.Secret)),
		middleware.ActiveUserRequired(db.DB),
		audit.Log(db.DB),
	)
	v2SaltCache.SetOptions(saltDBTables)
	v2SaltCache.AddRoutes(grpV2.Group("", middleware.SaltPermissionForMethodRequired(db.DB)))

}

func addDocRoutes(router *gin.Engine, frontend embed.FS) {
	router.GET("/docs/index.html", func(c *gin.Context) {
		file, err := frontend.ReadFile("web/dist/swagger.html")
		if err != nil {
			log.Error("failed to read swagger.html", zap.Error(err))
			c.Status(http.StatusInternalServerError)
			return
		}
		c.Data(http.StatusOK, "text/html; charset=utf-8", file)
	})
	router.GET("/docs", func(c *gin.Context) {
		c.Redirect(http.StatusMovedPermanently, "/docs/index.html")
	})
	router.GET("/docs/doc.json", ginSwagger.WrapHandler(swaggerfiles.Handler))
	router.GET("/docs/swagger-ui.css", ginSwagger.WrapHandler(swaggerfiles.Handler))
	router.GET("/docs/swagger-ui.css.map", ginSwagger.WrapHandler(swaggerfiles.Handler))
	router.GET("/docs/swagger-ui-bundle.js", ginSwagger.WrapHandler(swaggerfiles.Handler))
	router.GET("/docs/swagger-ui-bundle.js.map", ginSwagger.WrapHandler(swaggerfiles.Handler))
	router.GET("/docs/swagger-ui-standalone-preset.js", ginSwagger.WrapHandler(swaggerfiles.Handler))
	router.GET("/docs/swagger-ui-standalone-preset.js.map", ginSwagger.WrapHandler(swaggerfiles.Handler))
}

func addStaticRoutes(router *gin.Engine, frontend embed.FS) {
	addDocRoutes(router, frontend)

	assetsFS, err := fs.Sub(frontend, "web/dist/assets")
	if err != nil {
		log.Error("failed to get assetsFS", zap.Error(err))
		return
	}
	router.StaticFS("/assets", http.FS(assetsFS))

	staticFS, err := fs.Sub(frontend, "web/dist/static")
	if err != nil {
		log.Error("failed to get staticFS", zap.Error(err))
		return
	}
	router.StaticFS("/static", http.FS(staticFS))

	publicFS, err := fs.Sub(frontend, "web/dist/public")
	if err != nil {
		log.Error("failed to get publicFS", zap.Error(err))
		return
	}
	router.StaticFS("/public", http.FS(publicFS))

	faviconFS, err := fs.Sub(frontend, "web/dist/favicon")
	if err != nil {
		log.Error("failed to get faviconFS", zap.Error(err))
		return
	}
	router.StaticFS("/favicon", http.FS(faviconFS))

	router.GET("/manifest.json", func(c *gin.Context) {
		file, err := frontend.ReadFile("web/dist/manifest.json")
		if err != nil {
			log.Error("failed to read manifest.json", zap.Error(err))
			c.Status(http.StatusInternalServerError)
			return
		}
		c.Data(http.StatusOK, "application/json", file)
	})

	router.NoRoute(func(c *gin.Context) {
		config := struct {
			SaltAPIEndpoint   string
			Version           string
			GetStartedURL     string
			ForgotPasswordURL string
			CASServiceURL     string
		}{
			SaltAPIEndpoint:   saltOptions.ExternalURL,
			Version:           Version,
			GetStartedURL:     options.GetStartedURL,
			ForgotPasswordURL: options.ForgotPasswordURL,
			CASServiceURL:     casOptions.ServiceURL,
		}

		tmpl, err := template.ParseFS(frontend, "web/dist/index.html")
		if err != nil {
			log.Error("failed to parse index.html", zap.Error(err))
			c.Status(http.StatusInternalServerError)
			return
		}

		// Gin presets 404 here, but the frontend routes its own pages. Unknown API paths stay 404.
		if isFrontendPage(c.Request) {
			c.Status(http.StatusOK)
		}
		c.Header("Content-Type", "text/html; charset=utf-8")
		if err := tmpl.Execute(c.Writer, config); err != nil {
			log.Error("failed to execute template", zap.Error(err))
			c.Status(http.StatusInternalServerError)
		}
	})
}

// loggedPath leaves out the tickets and codes that sign-in services put in the address.
func loggedPath(param gin.LogFormatterParams) string {
	path := param.Request.URL.Path
	if path == config.CASCallbackPath || strings.HasPrefix(path, "/auth/") {
		return path
	}
	return param.Path
}

func isFrontendPage(request *http.Request) bool {
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		return false
	}
	for _, prefix := range []string{"/api/", "/auth/", "/docs/", "/hooks/"} {
		if strings.HasPrefix(request.URL.Path+"/", prefix) {
			return false
		}
	}
	return true
}
