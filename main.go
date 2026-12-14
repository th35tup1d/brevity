package main

import (
	"context"
	"crypto/tls"
	"embed"
	"io"
	"io/fs"
	"log"
	"net/http"
	_ "net/http/pprof"
	"os"
	"strings"
	"time"

	"github.com/segmentio/kafka-go"
	"github.com/segmentio/kafka-go/sasl/scram"
	"brevity/internal/config"
	"brevity/internal/database"
	"brevity/internal/handlers"
	"brevity/internal/middleware"
	"brevity/internal/repository"
	"brevity/internal/service"
)

//go:embed web/*
var contentEmbed embed.FS

func main() {
	// 1. Load configuration variables
	cfg := config.LoadConfig()

	// 2. Initialize PostgreSQL database connection pool
	pgPool, err := database.NewPostgresDB(cfg.DBConnStr)
	if err != nil {
		log.Fatalf("PostgreSQL connection error: %v", err)
	}
	defer pgPool.Close()

	// 3. Initialize Redis client
	redisClient, err := database.NewRedisClient()
	if err != nil {
		log.Fatalf("Redis connection error: %v", err)
	}
	defer redisClient.Close()

	// 4. Initialize Repositories & Services
	urlRepo := repository.NewURLRepository(pgPool)
	analyticsPool := service.NewAnalyticsWorkerPool(urlRepo, 10000, 5)
	defer analyticsPool.Stop()

	urlSvc := service.NewURLService(urlRepo, redisClient)
	urlHandler := handlers.NewURLHandler(urlSvc, pgPool, redisClient)

	ctx := context.Background()
	urlSvc.StartCleanupWorker(ctx, 1*time.Hour)

	// Initialize and start Kafka Analytics Consumer Worker with TLS & SASL Auth
	kafkaBroker := os.Getenv("KAFKA_BROKER")
	if kafkaBroker == "" {
		kafkaBroker = "kafka:9092"
	}

	kafkaUser := os.Getenv("KAFKA_USERNAME")
	kafkaPass := os.Getenv("KAFKA_PASSWORD")

	var kafkaDialer *kafka.Dialer
	if kafkaUser != "" && kafkaPass != "" {
		mechanism, err := scram.Mechanism(scram.SHA256, kafkaUser, kafkaPass)
		if err != nil {
			log.Fatalf("Failed to create Kafka SASL mechanism: %v", err)
		}

		kafkaDialer = &kafka.Dialer{
			Timeout:   10 * time.Second,
			DualStack: true,
			TLS: &tls.Config{
				InsecureSkipVerify: true, // Quick fix for testing, or load Aiven's CA cert properly
			}, // Required for Aiven cloud connection
			SASLMechanism: mechanism,
		}
		log.Println("--> 🔒 Configured Kafka client with TLS and SASL SCRAM-SHA-256 authentication.")
	} else {
		// Fallback for local unsecured Docker Compose setup
		kafkaDialer = &kafka.Dialer{
			Timeout:   10 * time.Second,
			DualStack: true,
		}
	}

	kafkaWriter := &kafka.Writer{
		Addr:     kafka.TCP(kafkaBroker),
		Topic:    "click-events",
		Balancer: &kafka.LeastBytes{},
		Transport: &kafka.Transport{
			TLS:         kafkaDialer.TLS,
			SASL:        kafkaDialer.SASLMechanism,
			DialTimeout: kafkaDialer.Timeout,
		},
	}
	defer kafkaWriter.Close()

	// Pass kafkaWriter into your URLHandler so it's not nil
	urlHandler = &handlers.URLHandler{
		DB:           pgPool,
		RedisClient:  redisClient,
		KafkaWriter:  kafkaWriter,
		URLSvc:       urlSvc,
		CacheEnabled: os.Getenv("CACHE_ENABLED") != "false",
	}

	log.Printf("Redirect cache enabled: %v", urlHandler.CacheEnabled)

	log.Println("--> 🚀 Starting Kafka analytics consumer worker...")
	go func() {
		if err := service.StartAnalyticsConsumerWithDialer(kafkaBroker, pgPool, kafkaDialer); err != nil {
			log.Printf("--> ❌ [CONSUMER ERROR] %v", err)
		}
	}()

	// 5. Setup HTTP routes & Middleware
	mux := http.NewServeMux()

	authHandler := &handlers.AuthHandler{
		DB: pgPool,
	}

	// API Routes with Explicit HTTP Methods
	mux.HandleFunc("POST /api/v1/register", authHandler.Register)
	mux.HandleFunc("POST /api/v1/login", authHandler.Login)
	mux.HandleFunc("GET /api/v1/my-urls", middleware.AuthMiddleware(urlHandler.GetMyURLs))
	mux.HandleFunc("GET /api/user/urls", middleware.AuthMiddleware(urlHandler.GetUserURLs))
	mux.HandleFunc("DELETE /api/v1/url/delete", middleware.AuthMiddleware(urlHandler.DeleteURL))
	mux.HandleFunc("GET /api/v1/analytics", middleware.AuthMiddleware(urlHandler.GetAnalytics))
	mux.HandleFunc("GET /dashboard.html", middleware.AuthMiddleware(urlHandler.Dashboard))

	secureAndRateLimitedHandler := middleware.RateLimiter(redisClient, 20, 1*time.Minute)(
		middleware.OptionalAuthMiddleware(urlHandler.ShortenURL),
	)
	mux.HandleFunc("POST /api/v1/shorten", secureAndRateLimitedHandler)

	// Set up embedded static file sub-FS
	webFS, err := fs.Sub(contentEmbed, "web")
	if err != nil {
		log.Fatalf("Failed to create embedded file system: %v", err)
	}

	serveFile := func(w http.ResponseWriter, r *http.Request, filename string) {
		file, err := webFS.Open(filename)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer file.Close()

		stat, err := file.Stat()
		if err != nil {
			http.NotFound(w, r)
			return
		}

		http.ServeContent(w, r, stat.Name(), stat.ModTime(), file.(io.ReadSeeker))
	}

	// Explicit Page Routes with Methods
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		serveFile(w, r, "index.html")
	})
	mux.HandleFunc("GET /index.html", func(w http.ResponseWriter, r *http.Request) {
		serveFile(w, r, "index.html")
	})
	mux.HandleFunc("GET /login.html", func(w http.ResponseWriter, r *http.Request) {
		serveFile(w, r, "login.html")
	})

	// Short Code Redirection Route
	mux.HandleFunc("GET /{code}", func(w http.ResponseWriter, r *http.Request) {
		code := r.PathValue("code")
		if code == "" || code == "index.html" || code == "dashboard.html" || code == "login.html" ||
			strings.HasPrefix(code, "api") || strings.Contains(code, ".") {
			http.NotFound(w, r)
			return
		}
		urlHandler.Redirect(w, r)
	})

	// Optional pprof server (profiling), on its own port, off by default
	if os.Getenv("PPROF_ENABLED") == "true" {
		go func() {
			log.Println("--> 🔬 pprof enabled on :6060")
			log.Println(http.ListenAndServe("0.0.0.0:6060", nil))
		}()
	}

	// 6. Start Server
	port := cfg.Port
	if port == "" {
		port = "8080"
	}

	log.Printf("Brevity production server running on port %s...", port)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}
