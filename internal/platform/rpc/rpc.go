package rpc

import (
	"log/slog"
	"net/http"
	"time"

	"connectrpc.com/connect"
)

func HandlerOptions(log *slog.Logger) connect.HandlerOption {
	return connect.WithHandlerOptions(
		connect.WithInterceptors(requestID(), logging(log)),
		recovered(log),
	)
}

// DefaultTimeout is how long a call to another service will take
const DefaultTimeout = 2 * time.Second

var httpClient = newHttpClient()

func NewClient[T any](
	newClient func(connect.HTTPClient, string, ...connect.ClientOption) T,
	baseURL string,
	log *slog.Logger,
) T {
	return newClient(httpClient, baseURL,
		connect.WithInterceptors(requestID(), logging(log), deadline(DefaultTimeout)))
}

func newHttpClient() *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Protocols = new(http.Protocols)
	t.Protocols.SetUnencryptedHTTP2(true)
	return &http.Client{
		Transport: t,
	}
}
