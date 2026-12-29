package bot

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"

	"vpn-bot/internal/payment"
	"vpn-bot/internal/service"
)

type WebhookServer struct {
	payService *service.PaymentService
	subService *service.SubscriptionService
	addr       string
	server     *http.Server
}

// NewWebhookServer accepts either a port ("8080") or an HTTP address (":8080").
func NewWebhookServer(port string, payService *service.PaymentService, providers *payment.Registry, subscriptions ...*service.SubscriptionService) *WebhookServer {
	if len(port) > 0 && !strings.Contains(port, ":") {
		port = ":" + port
	}
	ws := &WebhookServer{payService: payService, addr: port}
	if len(subscriptions) > 0 {
		ws.subService = subscriptions[0]
	}

	mux := http.NewServeMux()
	for _, method := range providers.Methods() {
		if verifier, ok := providers.Get(method.ID).(payment.WebhookVerifier); ok {
			mux.HandleFunc("/webhook/"+method.ID, ws.webhook(method.ID, verifier))
		}
	}
	mux.HandleFunc("/subscription/", ws.handleSubscription)
	ws.server = &http.Server{Addr: ws.addr, Handler: mux}
	return ws
}
func (ws *WebhookServer) Address() string            { return ws.addr }
func (ws *WebhookServer) Serve(l net.Listener) error { return ws.server.Serve(l) }
func (ws *WebhookServer) Start() error {
	return ws.server.ListenAndServe()
}

func (ws *WebhookServer) handleSubscription(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if ws.subService == nil {
		http.NotFound(w, r)
		return
	}
	token := strings.TrimPrefix(r.URL.Path, "/subscription/")
	if token == "" || strings.Contains(token, "/") {
		http.NotFound(w, r)
		return
	}
	configs, err := ws.subService.UnifiedConfigurations(r.Context(), token)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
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
			http.Error(w, "method not allowed", 405)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		id, err := v.VerifyWebhook(r.Header, body)
		if err != nil {
			http.Error(w, "invalid webhook", 401)
			return
		}
		if err = ws.payService.ProcessWebhook(r.Context(), provider, id); err != nil {
			http.Error(w, "verification unavailable", 503)
			return
		}
		_, _ = w.Write([]byte("OK"))
	}
}
