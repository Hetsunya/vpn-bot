package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"vpn-bot/internal/bot"
	"vpn-bot/internal/client/crypto"
	"vpn-bot/internal/client/panel"
	"vpn-bot/internal/config"
	"vpn-bot/internal/migrate"
	"vpn-bot/internal/model"
	"vpn-bot/internal/payment"
	"vpn-bot/internal/repository"
	"vpn-bot/internal/service"
	"vpn-bot/internal/worker"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	baseline := flag.Int("baseline", 0, "verify and record an existing schema version, then exit")
	only := flag.Bool("migrate-only", false, "apply pending migrations and exit")
	flag.Parse()
	hasBaseline := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "baseline" {
			hasBaseline = true
		}
	})
	if flag.NArg() != 0 || (hasBaseline && (*baseline <= 0 || *only)) {
		return errors.New("expected -migrate-only or -baseline N")
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	appCtx, cancelApp := context.WithCancel(context.Background())
	defer cancelApp()
	connect, cancelConnect := context.WithTimeout(appCtx, 15*time.Second)
	pool, err := repository.NewPostgres(connect, cfg.DatabaseDSN())
	cancelConnect()
	if err != nil {
		return errors.New("PostgreSQL connection failed; check DB_HOST, DB_PORT, DB_USER, DB_PASSWORD, DB_NAME, DB_SSL_MODE and server health")
	}
	defer pool.Close()
	if *baseline != 0 {
		if err := migrate.Baseline(appCtx, pool, migrate.FindDir(), *baseline); err != nil {
			return err
		}
		log.Printf("Recorded verified baseline %d", *baseline)
		return nil
	}
	if err := migrate.Apply(appCtx, pool, migrate.FindDir()); err != nil {
		return err
	}

	log.Print("PostgreSQL migrations are current")
	if *only {
		return nil
	}
	userRepo := repository.NewUserRepo(pool)
	serverRepo := repository.NewServerRepo(pool)
	subRepo := repository.NewSubRepo(pool)
	paymentRepo := repository.NewPaymentRepo(pool)
	nodeClientRepo := repository.NewNodeClientRepo(pool)
	var enabled []payment.PaymentProvider
	if cfg.CryptoEnabled {
		enabled = append(enabled, crypto.NewClient(cfg.CryptoAPIURL, cfg.CryptoAPIToken))
	}
	providers, err := payment.NewRegistry(enabled...)
	if err != nil {
		return err
	}
	subService := service.NewSubscriptionService(subRepo, serverRepo, nil, cfg.PanelSubPort, cfg.DefaultSubTrafficGB, nodeClientRepo)
	subService.SetPublicURL(cfg.PublicBaseURL)
	subService.SetPanelFactory(func(server model.Server) service.PanelClient {
		return panel.NewClient(server.PanelURL, server.PanelUsername, server.PanelPassword)
	})
	paymentService := service.NewPaymentService(paymentRepo, subService, providers)
	expiredWorker := worker.NewExpiredWorker(subService, time.Hour)
	telegramBot, err := bot.NewBot(cfg, subService, paymentService, userRepo, serverRepo)
	if err != nil {
		return errors.New("Telegram initialization failed. Check BOT_TOKEN, BOT_USERNAME and connectivity to Telegram")
	}
	paymentService.SetPaymentSuccessHandler(telegramBot.PaymentReceived)
	webhookServer := bot.NewWebhookServer(cfg.WebhookAddr, paymentService, providers, subService)
	listener, err := net.Listen("tcp", webhookServer.Address())
	if err != nil {
		return fmt.Errorf("listen on WEBHOOK_ADDR: %w", err)
	}
	quit, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	serveErr := make(chan error, 1)
	go telegramBot.Start()
	go func() { serveErr <- webhookServer.Serve(listener) }()
	go expiredWorker.Start(appCtx)
	select {
	case <-quit.Done():
	case err = <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("webhook server: %w", err)
		}
	}
	log.Println("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cancelApp()
	expiredWorker.Stop()
	telegramBot.Stop()
	if err := webhookServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown webhook server: %v", err)
	}
	log.Println("shutdown complete")
	return nil
}
