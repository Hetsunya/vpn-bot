package bot

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"vpn-bot/internal/payment"
	"vpn-bot/internal/repository"
	"vpn-bot/internal/service"
)

type WebhookServer struct {
	payService *service.PaymentService
	subService interface {
		UnifiedConfigurations(context.Context, string) ([]string, error)
	}
	publicURL func(string) string
	hooks     chan struct{}
	addr      string
	server    *http.Server
	Ready     func(context.Context) error
	Fresh     func() bool
	slots     chan struct{}
}

// NewWebhookServer accepts either a port ("8080") or an HTTP address (":8080").
func NewWebhookServer(port string, payService *service.PaymentService, providers *payment.Registry, subscriptions ...*service.SubscriptionService) *WebhookServer {
	if len(port) > 0 && !strings.Contains(port, ":") {
		port = ":" + port
	}
	ws := &WebhookServer{payService: payService, addr: port, hooks: make(chan struct{}, 8), slots: make(chan struct{}, 32)}
	if len(subscriptions) > 0 {
		ws.subService = subscriptions[0]
		ws.publicURL = subscriptions[0].PublicSubscriptionURL
	}

	mux := http.NewServeMux()
	for _, method := range providers.Methods() {
		if verifier, ok := providers.Get(method.ID).(payment.WebhookVerifier); ok {
			mux.HandleFunc("/webhook/"+method.ID, ws.webhook(method.ID, verifier))
		}
	}
	mux.HandleFunc("/subscription/", ws.handleSubscription)
	mux.HandleFunc("/connect/", ws.handleSubscription)
	mux.HandleFunc("/connect", func(w http.ResponseWriter, _ *http.Request) {
		privacyHeaders(w)
		http.Error(w, "Откройте «Подключить устройство» в боте.", http.StatusNotFound)
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if ws.Ready == nil || ws.Ready(ctx) != nil {
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("GET /workersz", func(w http.ResponseWriter, _ *http.Request) {
		if ws.Fresh == nil || !ws.Fresh() {
			http.Error(w, "worker stale", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	ws.server = &http.Server{Addr: ws.addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 150 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
	return ws
}
func (ws *WebhookServer) Address() string            { return ws.addr }
func (ws *WebhookServer) Serve(l net.Listener) error { return ws.server.Serve(l) }

func (ws *WebhookServer) handleSubscription(w http.ResponseWriter, r *http.Request) {
	privacyHeaders(w)
	connecting := strings.HasPrefix(r.URL.Path, "/connect/")
	prefix := "/subscription/"
	if connecting {
		prefix = "/connect/"
	}
	deny := func() {
		http.Error(w, "Ссылка недействительна. Проверьте подписку в боте.", http.StatusNotFound)
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if ws.subService == nil {
		deny()
		return
	}
	token := strings.TrimPrefix(r.URL.Path, prefix)
	id, err := uuid.Parse(token)
	if err != nil || token != id.String() || connecting && (r.URL.RawQuery != "" || r.URL.RawPath != "") {
		deny()
		return
	}
	select {
	case ws.slots <- struct{}{}:
		defer func() { <-ws.slots }()
	default:
		http.Error(w, "Слишком много запросов. Попробуйте позже.", http.StatusTooManyRequests)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	configs, err := ws.subService.UnifiedConfigurations(ctx, token)
	if errors.Is(err, repository.ErrNotFound) {
		deny()
		return
	}
	if err != nil || len(configs) == 0 {
		w.Header().Set("Retry-After", "30")
		http.Error(w, "Подключение временно недоступно. Повторите через 30 секунд.", http.StatusServiceUnavailable)
		return
	}
	if connecting {
		if ws.publicURL == nil {
			http.Error(w, "Попробуйте позже.", http.StatusServiceUnavailable)
			return
		}
		renderConnection(w, ws.publicURL(token))
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")

	_, _ = w.Write([]byte(strings.Join(configs, "\n") + "\n"))
}

func (ws *WebhookServer) Shutdown(ctx context.Context) error {
	if ws.server == nil {
		return nil
	}
	if err := ws.server.Shutdown(ctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("shutdown webhook server: %w", err)
	}
	return nil
}

func (ws *WebhookServer) webhook(provider string, v payment.WebhookVerifier) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		select {
		case ws.hooks <- struct{}{}:
			defer func() { <-ws.hooks }()
		default:
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		id, err := v.VerifyWebhook(r.Header, body)
		if err != nil {
			http.Error(w, "invalid webhook", http.StatusUnauthorized)
			return
		}
		if err = ws.payService.ProcessWebhook(r.Context(), provider, id); err != nil {
			http.Error(w, "verification unavailable", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("OK"))
	}
}
