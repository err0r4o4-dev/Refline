package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"refline/backend/internal/activity"
	"refline/backend/internal/ai"
	"refline/backend/internal/auth"
	"refline/backend/internal/branch"
	"refline/backend/internal/branchrule"
	"refline/backend/internal/config"
	"refline/backend/internal/database"
	"refline/backend/internal/github"
	"refline/backend/internal/health"
	"refline/backend/internal/member"
	"refline/backend/internal/middleware"
	"refline/backend/internal/notify"
	"refline/backend/internal/repository"
	"refline/backend/internal/settle"
	"refline/backend/internal/task"
	"refline/backend/internal/webhook"
	"refline/backend/internal/workspace"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		if errors.Is(err, errCheckFailed) {
			os.Exit(1)
		}
		logger.Error("API stopped", "error", err.Error())
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load(os.LookupEnv)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	command, err := parseCommand(os.Args[1:])
	if err != nil {
		return err
	}
	if command != "" {
		return runCommand(ctx, command, cfg)
	}
	authConfig, err := config.LoadAuth(os.LookupEnv, cfg.AppOrigin)
	if err != nil {
		return err
	}
	loginProxyKey, err := config.LoadLoginProxyKey(os.LookupEnv)
	if err != nil {
		return err
	}
	if len(loginProxyKey) > 0 && !authConfig.SecureCookies {
		return errors.New("APP_ORIGIN must use HTTPS when LOGIN_PROXY_HMAC_KEY is set")
	}
	appConfig, err := config.LoadGitHubApp(os.LookupEnv)
	if err != nil {
		return err
	}
	aiConfig, err := config.LoadAI(os.LookupEnv)
	if err != nil {
		return err
	}
	cipher, err := auth.NewTokenCipher(appConfig.TokenKey)
	if err != nil {
		return err
	}
	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	router := health.NewRouter(pool, logger)
	sharedLimit := middleware.NewSharedLimit(pool)
	provider := github.NewOAuth(authConfig.ClientID, authConfig.ClientSecret, authConfig.CallbackURL)
	authService := auth.NewService(pool, provider, authConfig.SessionSecret, cfg.AppOrigin, cipher)
	authHandler := auth.NewHandler(authService, authConfig.SecureCookies, logger).WithSharedLimit(sharedLimit).WithLoginProxyKey(loginProxyKey)
	authHandler.Register(router)

	api := github.NewAPI()
	repositories := repository.NewService(pool, api, authService, appConfig.Slug, logger)
	requireMembership := repositories.RequireGitHubMembership(authHandler.Require)
	workspace.NewService(pool, logger).RegisterReadAndUpdate(router, requireMembership)
	repositories.Register(router, requireMembership)
	repositories.RegisterManagedCreation(router, requireMembership)
	task.NewService(pool, repositories, logger).Register(router, requireMembership)
	var namingProvider branch.Provider
	if aiConfig.Enabled {
		namingProvider = ai.NewClient(aiConfig.BaseURL, aiConfig.APIKey, aiConfig.Model, aiConfig.Timeout)
	}
	branch.NewService(pool, repositories, namingProvider, aiConfig.Model, aiConfig.DailyLimit, logger).WithGlobalLimit(aiConfig.GlobalDailyLimit).Register(router, requireMembership)
	branch.NewCreationService(pool, repositories, api, logger).WithSharedLimit(sharedLimit).Register(router, requireMembership)
	branchrule.NewService(pool, repositories, api, logger).Register(router, requireMembership)
	notifications := notify.NewService(pool, cipher, notify.NewSender(nil), logger).WithSharedLimit(sharedLimit)
	notifications.Register(router, requireMembership)
	merges := branch.NewMergeService(pool, repositories, api, logger).WithSharedLimit(sharedLimit).WithNotifications(notifications)
	settler := settle.NewService(pool, repositories, api, logger).WithCommits(api, merges)
	if appConfig.PrivateKey != nil {
		settler.WithAppTokens(github.NewAppTokens(appConfig.AppID, appConfig.PrivateKey))
	}
	logger.Info("CI after a merge", "read_on_webhooks", appConfig.PrivateKey != nil)
	settler.Register(router, requireMembership)
	merges.WithSettler(settler).Register(router, requireMembership)
	member.NewService(pool, api, authService, logger).WithSharedLimit(sharedLimit).WithWorkspaceForget(repositories.ForgetWorkspace).Register(router, requireMembership)
	activity.NewService(pool, repositories, logger).Register(router, requireMembership)
	webhook.NewHandler(pool, appConfig.WebhookSecret, logger).WithNotifications(notifications).WithSettler(settler).Register(router)
	server := &http.Server{
		Addr: cfg.Address, Handler: router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 * 1024,
	}
	serveErr := make(chan error, 1)
	go func() {
		logger.Info("API starting", "address", cfg.Address)
		serveErr <- server.ListenAndServe()
	}()
	select {
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	}
}
