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
	"sync"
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
	probe := flag.Bool("healthcheck", false, "check readiness on the container port and exit")
	baseline := flag.Int("baseline", 0, "verify and record an existing schema version, then exit")
	encrypt := flag.Bool("encrypt-panels", false, "encrypt or rotate panel credentials and exit")
	only := flag.Bool("migrate-only", false, "apply pending migrations and exit")
	flag.Parse()
	if *probe {
		client := http.Client{Timeout: 3 * time.Second}
		resp, err := client.Get("http://127.0.0.1:8080/healthz")
		if err != nil {
			return errors.New("bot unavailable")
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != 204 {
			return errors.New("bot not ready")
		}
		return nil
	}
	hasBaseline := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "baseline" {
			hasBaseline = true
		}
	})
	if flag.NArg() != 0 || (*encrypt && (*only || hasBaseline)) || (hasBaseline && (*baseline <= 0 || *only)) {
		return errors.New("expected -migrate-only, -encrypt-panels or -baseline N")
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
	if *encrypt {
		return repository.EncryptPanels(appCtx, pool, cfg.PanelKey, cfg.PreviousPanelKey)
	}
	if len(cfg.PreviousPanelKey) > 0 {
		return errors.New("unset PANEL_PREVIOUS_KEY after rotation")
	}
	userRepo := repository.NewUserRepo(pool)
	serverRepo := repository.NewServerRepo(pool, cfg.PanelKey)
	servers, err := serverRepo.GetAll(appCtx)
	if err != nil {
		return fmt.Errorf("check panel credentials: %w", err)
	}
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
	subService := service.NewSubscriptionService(subRepo, serverRepo, cfg.DefaultSubTrafficGB, nodeClientRepo)
	subService.SetPublicURL(cfg.PublicBaseURL)
	subService.SetPanelFactory(func(server model.Server) service.PanelClient {
		return panel.NewClient(server.PanelURL, server.PanelUsername, server.PanelPassword)
	})
	if cfg.MasterSubURL != "" {
		if err := subService.EnableMaster(servers, cfg.MasterSubURL); err != nil {
			return err
		}
	}
	paymentService := service.NewPaymentService(paymentRepo, subService, providers)

	telegramBot, err := bot.NewBot(cfg, subService, paymentService, userRepo, serverRepo)
	if err != nil {
		return errors.New("cannot initialize Telegram: check BOT_TOKEN, BOT_USERNAME and connectivity to Telegram")
	}
	receipts := worker.Receipts{Store: repository.ReceiptStore{DB: pool}, Payments: paymentRepo, Send: telegramBot.PaymentReceived}
	paymentService.SetPaymentSuccessHandler(receipts.Notify)
	webhookServer := bot.NewWebhookServer(cfg.WebhookAddr, paymentService, providers, subService)
	webhookServer.Ready = pool.Ping
	listener, err := net.Listen("tcp", webhookServer.Address())
	if err != nil {
		return fmt.Errorf("listen on WEBHOOK_ADDR: %w", err)
	}
	quit, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	serveErr := make(chan error, 1)
	go telegramBot.Start()
	go func() { serveErr <- webhookServer.Serve(listener) }()
	var jobs sync.WaitGroup
	jobs.Go(func() { worker.RunSubscriptions(appCtx, subService) })
	jobs.Go(func() { receipts.Run(appCtx) })
	select {
	case <-quit.Done():
	case err = <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
	}
	log.Println("shutting down")
	cancelApp()
	jobs.Go(telegramBot.Stop)
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	if err := webhookServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown webhook server: %v", err)
	}
	jobs.Wait()
	log.Println("shutdown complete")
	return err
}
