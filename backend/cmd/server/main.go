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

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/mongo/readpref"

	"livepoll/internal/config"
	"livepoll/internal/handlers"
	"livepoll/internal/middleware"
	"livepoll/internal/models"
	"livepoll/internal/repository"
	"livepoll/internal/services"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	cfg, err := config.Load()
	if err != nil {
		logger.Error("config_load_failed", "error", err)
		os.Exit(1)
	}

	if cfg.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}

	startupCtx, cancelStartup := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelStartup()

	mongoClient, db, err := repository.ConnectMongo(startupCtx, cfg.MongoURI, cfg.MongoDB)
	if err != nil {
		logger.Error("mongo_connect_failed", "error", err)
		os.Exit(1)
	}

	redisClient, err := repository.ConnectRedis(startupCtx, cfg.RedisURL)
	if err != nil {
		logger.Error("redis_connect_failed", "error", err)
		_ = mongoClient.Disconnect(context.Background())
		os.Exit(1)
	}

	userRepo := repository.NewMongoUserRepo(db)
	if err := userRepo.EnsureIndexes(startupCtx); err != nil {
		logger.Error("user_index_failed", "error", err)
		_ = redisClient.Close()
		_ = mongoClient.Disconnect(context.Background())
		os.Exit(1)
	}

	pollRepo := repository.NewMongoPollRepo(db)
	if err := pollRepo.EnsureIndexes(startupCtx); err != nil {
		logger.Error("poll_index_failed", "error", err)
		_ = redisClient.Close()
		_ = mongoClient.Disconnect(context.Background())
		os.Exit(1)
	}

	voteRepo := repository.NewMongoVoteRepo(db)
	if err := voteRepo.EnsureIndexes(startupCtx); err != nil {
		logger.Error("vote_index_failed", "error", err)
		_ = redisClient.Close()
		_ = mongoClient.Disconnect(context.Background())
		os.Exit(1)
	}

	countsRepo := repository.NewRedisCountsRepo(redisClient)
	authService := services.NewAuthService(userRepo, cfg.JWTSecret)
	pollService := services.NewPollService(pollRepo, voteRepo, countsRepo, logger)
	voteService := services.NewVoteService(pollRepo, voteRepo, countsRepo, pollService, logger)
	voterIdentity := services.NewVoterIdentity(cfg.VoterSecret, cfg.IsProduction())
	hub := services.NewHub(redisClient, logger)

	router := gin.New()
	if err := router.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		logger.Error("trusted_proxies_failed", "error", err)
		_ = redisClient.Close()
		_ = mongoClient.Disconnect(context.Background())
		os.Exit(1)
	}

	router.Use(
		middleware.Recovery(logger),
		middleware.RequestLogger(logger),
		middleware.CORS(cfg.FrontendOrigin),
	)

	router.NoRoute(func(c *gin.Context) {
		models.WriteError(c, http.StatusNotFound, "not_found", "Route not found.")
	})

	healthHandler := handlers.NewHealthHandler(
		func(ctx context.Context) error {
			return mongoClient.Ping(ctx, readpref.Primary())
		},
		func(ctx context.Context) error {
			return redisClient.Ping(ctx).Err()
		},
		logger,
	)
	router.GET("/healthz", healthHandler.Check)

	authHandler := handlers.NewAuthHandler(authService, logger)
	pollHandler := handlers.NewPollHandler(pollService, voterIdentity, logger)
	voteHandler := handlers.NewVoteHandler(voteService, pollService, voterIdentity, hub, logger)
	requireAuth := middleware.RequireAuth(authService.ParseToken)
	authRateLimit := middleware.RateLimit(redisClient, logger, "auth", 30, time.Minute)
	voteRateLimit := middleware.RateLimit(redisClient, logger, "vote", 30, time.Minute)

	api := router.Group("/api")
	{
		auth := api.Group("/auth")
		auth.POST("/signup", authRateLimit, authHandler.Signup)
		auth.POST("/login", authRateLimit, authHandler.Login)

		api.GET("/me", requireAuth, authHandler.Me)

		polls := api.Group("/polls")
		polls.POST("", requireAuth, pollHandler.Create)
		polls.GET("/mine", requireAuth, pollHandler.ListMine)
		polls.GET("/:id", pollHandler.GetByID)
		polls.POST("/:id/vote", voteRateLimit, voteHandler.Vote)
		polls.POST("/:id/close", requireAuth, pollHandler.Close)
		polls.DELETE("/:id", requireAuth, pollHandler.Delete)
		polls.GET("/:id/stream", voteHandler.Stream)
	}

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		// WriteTimeout stays 0 so long-lived SSE streams are not terminated.
		IdleTimeout: 120 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("server_starting", "port", cfg.Port, "env", cfg.AppEnv)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-serverErr:
		logger.Error("server_failed", "error", err)
	case sig := <-stop:
		logger.Info("shutdown_signal_received", "signal", sig.String())
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()

	// Close SSE hub first so open streams exit instead of blocking server shutdown.
	hub.Shutdown()

	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("server_shutdown_failed", "error", err)
	}
	if err := redisClient.Close(); err != nil {
		logger.Error("redis_close_failed", "error", err)
	}
	if err := mongoClient.Disconnect(shutdownCtx); err != nil {
		logger.Error("mongo_disconnect_failed", "error", err)
	}

	logger.Info("server_stopped")
}
