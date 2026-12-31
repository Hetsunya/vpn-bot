package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"

	"strings"
	"sync"
	"syscall"
	"time"

	"vpn-bot/internal/bot"
	"vpn-bot/internal/client/crypto"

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
	initController := flag.Bool("init-controller", false, "read first encrypted master configuration from stdin")
	action := flag.String("subscription-action", "", "owner maintenance action, read JSON from stdin")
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
	if (*initController || *action != "") && (*encrypt || *only || hasBaseline || (*initController && *action != "")) {
		return errors.New("choose one maintenance command")
	}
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
	input := json.NewDecoder(io.LimitReader(os.Stdin, 8192))
	input.DisallowUnknownFields()
	if *action != "" {
		var request struct {
			SubscriptionID, Reason string
			Actor                  int64
		}
		if input.Decode(&request) != nil || input.Decode(new(any)) != io.EOF || !authorizedOwner(cfg.AdminIDs, request.Actor, request.Reason) {
			return errors.New("expected authorized local operator request")
		}
		if err := repository.Administer(appCtx, pool, request.SubscriptionID, request.Actor, *action, request.Reason); err != nil {
			return errors.New("subscription action rejected, check state and owner input")
		}
		return nil
	}
	userRepo := repository.NewUserRepo(pool)
	serverRepo := repository.NewServerRepo(pool, cfg.PanelKey)
	servers, err := serverRepo.GetAll(appCtx)
	if err != nil {
		return fmt.Errorf("check panel credentials: %w", err)
	}
	subRepo := repository.NewSubRepo(pool)
	paymentRepo := repository.NewPaymentRepo(pool)
	jobsStore := &repository.DeliveryStore{DB: pool}
	subService := service.NewSubscriptionService(subRepo, jobsStore, cfg.PublicBaseURL)

	if *initController {
		var v model.Server
		if len(servers) != 0 || input.Decode(&v) != nil || input.Decode(new(any)) != io.EOF {
			return errors.New("expected empty controller table and valid master JSON on stdin")
		}
		v.IsActive = true
		if err := subService.EnableMaster([]model.Server{v}, cfg.MasterSubURL, cfg.MasterTopology, cfg.MasterTargets); err != nil {
			return err
		}
		if err := serverRepo.Create(appCtx, &v); err != nil {
			return errors.New("cannot store master credentials")
		}
		return nil
	}
	if err := subService.EnableMaster(servers, cfg.MasterSubURL, cfg.MasterTopology, cfg.MasterTargets); err != nil {
		return err
	}
	if err := subService.SchedulePolicy(appCtx); err != nil {
		return errors.New("cannot schedule catalog refresh")
	}
	var enabled []payment.PaymentProvider
	if cfg.CryptoEnabled {
		enabled = append(enabled, crypto.NewAccountClient(cfg.CryptoAPIURL, cfg.CryptoAPIToken, cfg.CryptoAppID))
	}
	providers, err := payment.NewRegistry(enabled...)
	if err != nil {
		return err
	}
	paymentService := service.NewPaymentService(paymentRepo, subService, providers)

	wake := make(chan struct{}, 1)
	paymentService.Wake = wake
	paymentService.Reviews = &repository.Settlements{DB: pool}
	var health worker.Health
	webhookServer := bot.NewWebhookServer(cfg.WebhookAddr, paymentService, providers, subService)
	webhookServer.Ready = pool.Ping
	webhookServer.Fresh = health.Fresh
	listener, err := net.Listen("tcp", webhookServer.Address())
	if err != nil {
		return fmt.Errorf("listen on WEBHOOK_ADDR: %w", err)
	}
	quit, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	serveErr := make(chan error, 1)

	go func() { serveErr <- webhookServer.Serve(listener) }()
	var jobs sync.WaitGroup
	jobs.Go(func() { paymentService.RunRecovery(appCtx, *paymentService.Reviews) })
	jobs.Go(func() { health.Expire(appCtx, subService, wake) })
	jobs.Go(func() { health.Deliver(appCtx, subService, wake) })
	jobs.Go(func() {
		for appCtx.Err() == nil {
			tg, err := bot.NewBot(cfg, subService, paymentService, userRepo)
			if err == nil {
				receipts := worker.Receipts{Store: repository.ReceiptStore{DB: pool}, Payments: paymentRepo, Send: tg.PaymentReceived}
				done := make(chan struct{})
				go func() { defer close(done); receipts.Run(appCtx) }()
				go tg.Start()
				<-appCtx.Done()
				tg.Stop()
				<-done
				return
			}
			log.Print("Telegram initialization failed, retrying in 15 seconds")
			select {
			case <-appCtx.Done():
				return
			case <-time.After(15 * time.Second):
			}
		}
	})
	select {
	case <-quit.Done():
	case err = <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
	}
	log.Println("shutting down")
	cancelApp()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	if err := webhookServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown webhook server: %v", err)
	}
	jobs.Wait()
	log.Println("shutdown complete")
	return err
}

func authorizedOwner(admins []int64, actor int64, reason string) bool {
	return len(admins) == 1 && admins[0] == actor && actor > 0 && strings.TrimSpace(reason) != ""
}
