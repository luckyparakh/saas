package rpc

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"connectrpc.com/connect"
)

// requestID read ID from header or ctx, creates new if none has an ID.
// it runs on both server and client side (a service can act like client if call another service internally)
func requestID() connect.UnaryInterceptorFunc {
	return func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			id := cmp.Or(req.Header().Get(HeaderRequestID), RequestID(ctx))
			if id == "" {
				id = NewRequestID()
			}
			req.Header().Set(HeaderRequestID, id)
			return next(WithRequestID(ctx, id), req)
		}
	}
}

// logging add how much time it took for this call to run, logs in case of error (both client and server) and logs every call to Server
func logging(l *slog.Logger) connect.UnaryInterceptorFunc {
	return func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			startTime := time.Now()
			res, err := next(ctx, req)
			code, failed := classify(err)
			attrs := []any{
				//It's the full name: package, service and method.
				"procedure", req.Spec().Procedure, // /pulse.identity.v1.OrganizationService/CreateOrganization
				"code", code,
				"ms", time.Since(startTime).Milliseconds(),
				"request_id", RequestID(ctx),
			}
			server := !req.Spec().IsClient
			switch {
			case failed:
				l.ErrorContext(ctx, "rpc failed", append(attrs, "err", err.Error())...)
			case server:
				l.InfoContext(ctx, "rpc", attrs...)
			}
			if server && code == connect.CodeInternal.String() {
				err = internal()
			}
			return res, err
		}
	}
}

// classify the error and tell if server side fails like a bug, or dependency down or a deadline.
// An error with no code counts as internal
func classify(err error) (code string, failed bool) {
	switch c := connect.CodeOf(err); {
	case err == nil:
		return "ok", false
	case errors.Is(err, context.Canceled):
		return connect.CodeCanceled.String(), false
	case c == connect.CodeUnknown, c == connect.CodeInternal:
		return connect.CodeInternal.String(), true
	case c == connect.CodeUnavailable || c == connect.CodeDeadlineExceeded:
		return c.String(), true
	default:
		// not found or invalid arg, comes here and these are not server issues
		return c.String(), false
	}
}

// internal logs only "internal error" to outside world, details DB name,IP etc in error get logs in our server logs, not shown to outer world
func internal() error {
	return connect.NewError(connect.CodeInternal, errors.New("internal error"))
}

// For Panic, log stack trace and for outside share it as internal server error
func recovered(l *slog.Logger) connect.HandlerOption {
	return connect.WithRecover(func(ctx context.Context, s connect.Spec, _ http.Header, a any) error {
		l.ErrorContext(ctx, "panic", "procedure", s.Procedure, "panic", fmt.Sprint(a),
			"stack", string(debug.Stack()), "request_id", RequestID(ctx))
		return internal()
	})
}

// deadline gives atmost d time to call, caller with less than d keeps its deadline
func deadline(d time.Duration) connect.UnaryInterceptorFunc {
	return func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			ctx, cancel := context.WithTimeout(ctx, d)
			defer cancel()
			return next(ctx, req)
		}
	}
}
