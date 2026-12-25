package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"time"
)

type Check func(context.Context) error

type Server struct {
	log    *slog.Logger
	mux    *http.ServeMux
	checks map[string]Check
}

func New(log *slog.Logger) *Server {
	s := &Server{
		log:    log,
		mux:    http.NewServeMux(),
		checks: map[string]Check{},
	}
	s.mux.HandleFunc("GET /healthz", s.healthz)
	s.mux.HandleFunc("GET /readyz", s.readyz)
	return s
}

// Check health of service only
func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Check readiness of service by checking its dependencies like DB etc.
// Gives 503 if any dependency not working
func (s *Server) readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	status, res := http.StatusOK, make(map[string]string, len(s.checks))
	for name, check := range s.checks {
		res[name] = "ok"
		if err := check(ctx); err != nil {
			s.log.WarnContext(ctx, "not ready", "check", name, "error", err)
			status = http.StatusServiceUnavailable
			res[name] = "down"
		}
	}
	writeJSON(w, status, res)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// Handle adds new route to mux
// it uses pattern like "GET /healthz"
func (s *Server) Handle(pattern string, h http.Handler) {
	s.mux.Handle(pattern, h)
}

// AddCheck adds checks checked by /readyz
func (s *Server) AddCheck(name string, check Check) {
	s.checks[name] = check
}

// ServeHTTP serve matched request to handler
// Satisfy httpHandler interface
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) Run(ctx context.Context, addr string, grace time.Duration) error {
	// Uses HTTP/1.1 and HTTP/2 unencrypted
	// By default go server HTTP/2 with TLS 
	// but in our internal network services can talk over HTTP/2 W/O TLS, as it support many call on same connection and GRPC needs it
	// HTTP/2 w/o tls is called as h2c (http with cleartext).
	protocol := new(http.Protocols)
	protocol.SetHTTP1(true)
	protocol.SetUnencryptedHTTP2(true)
	srv := http.Server{
		Handler:           s,
		Protocols:         protocol,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(s.log.Handler(), slog.LevelWarn),
	}

	l, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}

	s.log.Info("listening", "addr", l.Addr().String())

	// Buffer of one so that go routine can send error w/o being blocked esp. when Shutdown is called, Serve will send error but noone would be there to listen
	// on channel because code is at Shutdown line below the select.
	errc := make(chan error, 1)

	go func() {
		errc <- srv.Serve(l)
	}()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}

	s.log.Info("shuting down", "grace", grace.String())
	newCtx, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()

	if err := srv.Shutdown(newCtx); err != nil {
		return err
	}
	s.log.Info("stopped")
	return nil
}
