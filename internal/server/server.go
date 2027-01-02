package server

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	_ "github.com/lib/pq"

	_ "bureaucat/docs"
	"bureaucat/internal/activity"
	"bureaucat/internal/assistant"
	"bureaucat/internal/auth"
	"bureaucat/internal/canvas"
	"bureaucat/internal/handlers"
	"bureaucat/internal/mattermostbot"
	"bureaucat/internal/mcpserver"
	"bureaucat/internal/notifications"
	"bureaucat/internal/notifier"
	"bureaucat/internal/store"
	"bureaucat/internal/uploads"
	"bureaucat/internal/webhooks"
)

// AuthConfig holds authentication configuration
type AuthConfig struct {
	JWTSecret              string
	AccessTokenExpiryMins  int
	RefreshTokenExpiryDays int
}

// Server wraps the Echo server with application configuration
type Server struct {
	echo                 *echo.Echo
	devMode              bool
	db                   *sql.DB
	pool                 *pgxpool.Pool
	store                store.Querier
	authManager          *auth.Manager
	authHandler          *handlers.AuthHandler
	adminHandler         *handlers.AdminHandler
	uploadHandler        *handlers.UploadHandler
	workspaceHandler     *handlers.WorkspaceHandler
	projectHandler       *handlers.ProjectHandler
	pageHandler          *handlers.PageHandler
	canvasService        *canvas.Service
	taskHandler          *handlers.TaskHandler
	viewHandler          *handlers.ViewHandler
	commentHandler       *handlers.CommentHandler
	attachmentHandler    *handlers.AttachmentHandler
	cycleHandler         *handlers.CycleHandler
	moduleHandler        *handlers.ModuleHandler
	settingsHandler      *handlers.SettingsHandler
	ogHandler            *handlers.OGHandler
	importHandler        *handlers.ImportHandler
	oauthHandler         *handlers.OAuthHandler
	patHandler           *handlers.PATHandler
	searchHandler        *handlers.SearchHandler
	releasesHandler      *handlers.ReleasesHandler
	assistantHandler     *handlers.AssistantHandler
	mcpHandler           http.Handler
	activityService      *activity.Service
	notificationService  *notifier.Service
	notificationsService *notifications.Service
	notificationsHandler *handlers.NotificationHandler
	uploadService        *uploads.Service
	stopWorkers          context.CancelFunc
	webhookService       *webhooks.Service
	webhookHandler       *handlers.WebhookHandler
	webhookWorker        sync.WaitGroup
	http                 *http.Server
	drained              chan struct{}
	distFS               fs.FS
	linkIconsURL         string
}

// New creates a new Server instance
// distFS should be provided in production mode (non-dev) for serving embedded static files
func New(devMode bool, dbURL string, authConfig AuthConfig, distFS fs.FS) (*Server, error) {
	e := echo.New()

	// Middleware
	e.Use(middleware.RequestLogger())
	e.Use(middleware.Recover())

	srv := &Server{
		echo:    e,
		devMode: devMode,
		distFS:  distFS,
		http:    &http.Server{Handler: e, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute},
		drained: make(chan struct{}),
	}

	linkIconsURL, err := envLinkIcons()
	if err != nil {
		return nil, err
	}
	srv.linkIconsURL = linkIconsURL

	// Open database connection if URL provided
	if dbURL != "" {
		// sql.DB for health checks (existing)
		db, err := sql.Open("postgres", dbURL)
		if err != nil {
			return nil, fmt.Errorf("failed to open sql.DB: %w", err)
		}
		srv.db = db

		// pgxpool for sqlc queries
		pool, err := pgxpool.New(context.Background(), dbURL)
		if err != nil {
			return nil, fmt.Errorf("failed to create pgx pool: %w", err)
		}
		srv.pool = pool
		srv.store = store.New(pool)
	}

	// Initialize auth manager
	srv.authManager = auth.NewManager(auth.Config{
		JWTSecret:              authConfig.JWTSecret,
		AccessTokenExpiryMins:  authConfig.AccessTokenExpiryMins,
		RefreshTokenExpiryDays: authConfig.RefreshTokenExpiryDays,
	})

	// Initialize handlers
	if srv.store != nil {
		srv.authHandler = handlers.NewAuthHandler(srv.store, srv.authManager, devMode)
		srv.adminHandler = handlers.NewAdminHandler(srv.store, srv.pool, srv.authManager, devMode)

		// Initialize upload service (S3-backed)
		maxUploadSize := int64(10 * 1024 * 1024) // 10MB default
		if sizeStr := os.Getenv("MAX_UPLOAD_SIZE"); sizeStr != "" {
			if size, err := strconv.ParseInt(sizeStr, 10, 64); err == nil {
				maxUploadSize = size
			}
		}
		uploadService, err := uploads.NewService(uploads.Config{
			S3Endpoint:  os.Getenv("S3_ENDPOINT"),
			BucketName:  os.Getenv("FILES_BUCKET_NAME"),
			AccessKeyID: os.Getenv("FILES_BUCKET_ACCESS_KEY_ID"),
			SecretKey:   os.Getenv("FILES_BUCKET_SECRET_ACCESS_KEY"),
			Region:      os.Getenv("S3_REGION"),
			MaxFileSize: maxUploadSize,
		})
		if err != nil {
			return nil, fmt.Errorf("failed to create upload service: %w", err)
		}
		srv.uploadService = uploadService
		srv.uploadHandler = handlers.NewUploadHandler(srv.store, uploadService)

		// Initialize per-user in-app notifications service, then wire it into the
		// activity service so every logged activity fans out to participants.
		window, err := envDuration("NOTIFICATION_WINDOW")
		if err != nil {
			return nil, err
		}
		emailInterval, err := envDuration("NOTIFICATION_EMAIL_INTERVAL")
		if err != nil {
			return nil, err
		}
		srv.notificationsService = notifications.NewService(srv.store, srv.pool, window, emailInterval)
		srv.notificationsHandler = handlers.NewNotificationHandler(srv.store)

		workerCtx, stopWorkers := context.WithCancel(context.Background())
		srv.stopWorkers = stopWorkers
		go srv.notificationsService.RunEmailDigest(workerCtx)

		// Initialize activity service
		srv.activityService = activity.NewService(srv.store, srv.notificationsService)

		srv.webhookService = webhooks.NewService(srv.store, srv.pool)
		srv.webhookHandler = handlers.NewWebhookHandler(srv.store, srv.pool, srv.webhookService)
		srv.webhookWorker.Add(1)
		go func() {
			defer srv.webhookWorker.Done()
			srv.webhookService.Run(workerCtx)
		}()

		// Initialize notification service (loads providers dynamically from settings)
		srv.notificationService = notifier.NewService(srv.store)

		// Initialize workspace, project and task handlers
		srv.workspaceHandler = handlers.NewWorkspaceHandler(srv.store, srv.pool)
		srv.projectHandler = handlers.NewProjectHandler(srv.store, srv.pool)
		canvasService, err := canvas.NewService(srv.store, srv.pool)
		if err != nil {
			return nil, fmt.Errorf("failed to create canvas service: %w", err)
		}
		srv.canvasService = canvasService
		go canvasService.Run(workerCtx)
		srv.pageHandler = handlers.NewPageHandler(srv.store, srv.pool, canvasService)
		srv.taskHandler = handlers.NewTaskHandler(srv.store, srv.pool, store.NewFilterRunner(srv.pool), srv.activityService, srv.notificationService)
		srv.viewHandler = handlers.NewViewHandler(srv.store)
		srv.commentHandler = handlers.NewCommentHandler(srv.store, srv.pool, srv.activityService, srv.notificationService)
		srv.attachmentHandler = handlers.NewAttachmentHandler(srv.store, uploadService)
		srv.cycleHandler = handlers.NewCycleHandler(srv.store)
		srv.moduleHandler = handlers.NewModuleHandler(srv.store)
		srv.settingsHandler = handlers.NewSettingsHandler(srv.store)
		srv.oauthHandler = handlers.NewOAuthHandler(srv.store, srv.authManager, srv.authHandler, devMode)
		srv.ogHandler = handlers.NewOGHandler(srv.store)
		srv.importHandler = handlers.NewImportHandler(srv.pool)
		srv.patHandler = handlers.NewPATHandler(srv.store, srv.pool)
		srv.searchHandler = handlers.NewSearchHandler(srv.store, store.NewSearchRunner(srv.pool))
		srv.releasesHandler = handlers.NewReleasesHandler(srv.store)
		go srv.releasesHandler.Run(workerCtx)

		// Assistant tools call back into this router as the requesting user.
		assistantService := assistant.NewService(srv.store, e, srv.authManager, srv.uploadService)
		srv.assistantHandler = handlers.NewAssistantHandler(srv.store, assistantService)
		go mattermostbot.New(srv.store, assistantService).Run(workerCtx)
		srv.mcpHandler = mcpserver.Handler(srv.store, assistantService)
	}

	// Register routes
	srv.registerRoutes()

	// Set up static file serving
	if devMode {
		// Dev mode: proxy to Nuxt dev server
		srv.setupProxy()
	} else if distFS != nil {
		// Production mode: serve embedded static files
		srv.setupStatic(distFS)
	}

	return srv, nil
}

// envDuration parses an optional duration env var such as "15m"; unset returns 0.
func envDuration(key string) (time.Duration, error) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration such as 15m, got %q", key, v)
	}
	return d, nil
}

// Close closes any open resources
func (s *Server) Close() error {
	// WebSockets outlive http.Server.Shutdown. Closing them releases the canvas locks.
	if s.canvasService != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := s.canvasService.Close(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "Closing canvases: %v\n", err)
		}
		cancel()
	}
	if s.stopWorkers != nil {
		s.stopWorkers()
	}
	// Let in-flight webhook deliveries record their result before the pool closes.
	s.webhookWorker.Wait()
	if s.pool != nil {
		s.pool.Close()
	}
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

// Start serves HTTP until Shutdown has drained running requests.
func (s *Server) Start(addr string) error {
	s.http.Addr = addr
	fmt.Printf("Listening on %s\n", addr)
	err := s.http.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		<-s.drained
		return nil
	}
	return err
}

// Shutdown stops accepting requests, waits for running ones until ctx ends, then closes resources.
func (s *Server) Shutdown(ctx context.Context) error {
	defer close(s.drained)
	err := s.http.Shutdown(ctx)
	return errors.Join(err, s.Close())
}

// Echo returns the underlying Echo instance
func (s *Server) Echo() *echo.Echo {
	return s.echo
}
