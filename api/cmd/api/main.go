package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/gin-gonic/gin"

	"github.com/tesserix/tiffin-service/api/internal/analytics"
	"github.com/tesserix/tiffin-service/api/internal/auth"
	"github.com/tesserix/tiffin-service/api/internal/availability"
	"github.com/tesserix/tiffin-service/api/internal/chat"
	"github.com/tesserix/tiffin-service/api/internal/customers"
	"github.com/tesserix/tiffin-service/api/internal/db"
	"github.com/tesserix/tiffin-service/api/internal/delivery"
	"github.com/tesserix/tiffin-service/api/internal/dispatch"
	"github.com/tesserix/tiffin-service/api/internal/httpapi"
	"github.com/tesserix/tiffin-service/api/internal/kitchen"
	"github.com/tesserix/tiffin-service/api/internal/loyalty"
	"github.com/tesserix/tiffin-service/api/internal/marketing"
	"github.com/tesserix/tiffin-service/api/internal/media"
	"github.com/tesserix/tiffin-service/api/internal/menu"
	"github.com/tesserix/tiffin-service/api/internal/orders"
	"github.com/tesserix/tiffin-service/api/internal/pii"
	"github.com/tesserix/tiffin-service/api/internal/secrets"
	"github.com/tesserix/tiffin-service/api/internal/seed"
	"github.com/tesserix/tiffin-service/api/internal/settings"
)

func main() {
	key := []byte(os.Getenv("LOG_KEY"))
	if len(key) == 0 && os.Getenv("AWS_LAMBDA_FUNCTION_NAME") == "" && env("APP_ENV", "local") == "local" {
		key = make([]byte, 32)
		_, _ = rand.Read(key)
	}
	if len(key) != 32 {
		os.Exit(1)
	}
	sink, err := pii.Encrypted(os.Stdout, key)
	if err != nil {
		os.Exit(1)
	}
	log := slog.New(sink)
	slog.SetDefault(log)
	if err := run(log); err != nil {
		log.Error("fatal")
		os.Exit(1)
	}
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	appEnv, authMode := env("APP_ENV", "local"), env("AUTH_MODE", "dev")
	local := appEnv == "local" && authMode == "dev" && os.Getenv("AWS_LAMBDA_FUNCTION_NAME") == ""
	client := os.Getenv("COGNITO_CLIENT_ID")
	origin := os.Getenv("ORIGIN_KEY")
	dsn := env("DATABASE_URL", "postgres://tiffin:tiffin@localhost:55440/tiffin?sslmode=disable")
	key := os.Getenv("SECRETS_KEY")
	var stripeID string
	if !local {
		account, err := os.ReadFile("/var/task/stripe-account")
		if err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("read Stripe account configuration: %w", err)
		}
		stripeID = strings.TrimSpace(string(account))
		if appEnv != "production" || authMode != "cognito" || client == "" || os.Getenv("PGHOST") == "" ||
			os.Getenv("PGPASSWORD") == "" || len(key) != 32 || len(origin) < 32 || os.Getenv("SEED") == "true" {
			return fmt.Errorf("invalid production environment or authentication configuration")
		}
		dsn = "dbname=mothersden user=mothersden_app sslmode=verify-full sslrootcert=/var/task/rds.pem pool_max_conns=1 connect_timeout=4"
		key = base64.StdEncoding.EncodeToString([]byte(key))
	} else {
		client = ""
		origin = ""
	}
	gin.SetMode(gin.ReleaseMode)

	pool, err := db.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()
	if local {
		if err := db.Migrate(ctx, pool); err != nil {
			return err
		}
	}

	signer, err := auth.NewSigner(os.Getenv("AUTH_SIGNING_KEY"), time.Now)
	if err != nil {
		return err
	}
	box, err := secrets.NewBox(key)
	if err != nil {
		return err
	}
	var photos httpapi.Photos
	if bucket := os.Getenv("S3_BUCKET"); bucket != "" {
		s3, err := media.NewS3(ctx, media.Config{Endpoint: os.Getenv("S3_ENDPOINT"), Bucket: bucket, Region: env("AWS_REGION", "ap-southeast-2"),
			AccessKey: os.Getenv("S3_ACCESS_KEY"), SecretKey: os.Getenv("S3_SECRET_KEY")})
		if err != nil {
			return err
		}
		if os.Getenv("S3_ENDPOINT") != "" {
			if err := s3.EnsureBucket(ctx); err != nil {
				return err
			}
		}
		photos = s3
	}

	st := settings.NewStore(pool)
	marketingConfig := marketing.RuntimeConfig()
	var geo customers.Geocoder = customers.DevGeocoder{}
	if !local {
		cfg, err := config.LoadDefaultConfig(ctx)
		if err != nil {
			return fmt.Errorf("load location configuration: %w", err)
		}
		geo = customers.NewLocation(cfg)
		marketingConfig.Identity = cfg.Credentials
	}
	cust := customers.NewService(pool, st, geo)
	if local {
		if err := cust.EnsureAdmins(ctx, strings.Split(os.Getenv("ADMIN_EMAILS"), ",")); err != nil {
			return err
		}
	}
	menuSvc := menu.NewService(menu.NewStore(pool), st, time.Now)
	if os.Getenv("SEED") == "true" {
		if err := seed.Run(ctx, pool, menuSvc, loyalty.NewService(pool, st), st, time.Now()); err != nil {
			return err
		}
	}

	kit := kitchen.NewService(pool, st)
	loy := loyalty.NewService(pool, st)
	chats := chat.NewService(pool)
	if local {
		if err := loy.Backfill(ctx); err != nil {
			return err
		}
		go expireChats(ctx, chats, log)
	}
	var archive orders.ArchiveStore
	if bucket := os.Getenv("ARCHIVE_BUCKET"); bucket != "" {
		archive, err = media.NewS3(ctx, media.Config{Bucket: bucket, Region: os.Getenv("AWS_REGION")})
		if err != nil {
			return err
		}
	}
	var publisher *dispatch.Service
	if url := os.Getenv("DELIVERY_QUEUE"); url != "" {
		publisher, err = dispatch.New(ctx, pool, url)
		if err != nil {
			return err
		}
	}
	orderService := orders.NewService(pool, st, time.Now)
	if !local {
		orderService.Router = geo
	}
	handler := httpapi.New(httpapi.Deps{
		Marketing: &marketing.Service{Pool: pool, Config: marketingConfig},
		Publisher: publisher, Archive: archive, SocketURL: os.Getenv("SOCKET_URL"), SocketKey: os.Getenv("SOCKET_KEY"),
		Menu: menuSvc, Customers: cust, Orders: orderService, Kitchen: kit, Availability: availability.NewService(pool, time.Now), Loyalty: loy,
		Delivery: delivery.NewService(pool, st, kit, time.Now), Chat: chats,
		Analytics: analytics.NewService(pool), Secrets: secrets.NewStore(pool, box), Settings: st, Photos: photos,
		Signer: signer, DevAuth: local, CognitoID: client, OriginKey: origin, StripeID: stripeID, Now: time.Now, Log: log,
		GoogleID: os.Getenv("GOOGLE_CLIENT_ID"),
	})
	var entry http.Handler = handler
	if !local {
		entry = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer db.ReleaseIdle(pool)
			handler.ServeHTTP(w, r)
		})
	}
	srv := &http.Server{Addr: ":" + env("PORT", "8080"), Handler: entry,
		ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelError),

		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}

	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Info("listening")
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}

func expireChats(ctx context.Context, chats *chat.Service, log *slog.Logger) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		if err := chats.Expire(ctx, time.Now()); err != nil && ctx.Err() == nil {
			log.Error("expire chats")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
