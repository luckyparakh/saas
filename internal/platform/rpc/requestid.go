package rpc

import (
	"context"
	"crypto/rand"
)

const RequestHeaderKey = "X_REQUEST_ID"

type requestid string

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestid(RequestHeaderKey), id)
}

func GetRequestID(ctx context.Context) string {
	v, ok := ctx.Value(RequestHeaderKey).(requestid)
	if !ok {
		return ""
	}
	return string(v)
}

func NewRequestID() string {
	return rand.Text()
}
