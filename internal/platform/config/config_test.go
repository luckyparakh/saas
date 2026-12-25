package config

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		service string
		addr    string
		getenv  func(string) string
		kvMap   map[string]string
		wantErr string
		dbURL   string
	}{
		{
			name:    "successProd",
			service: "identity",
			addr:    ":8081",
			kvMap: map[string]string{
				"PULSE_ENV":    "prod",
				"DATABASE_URL": "postgres://prod:prod",
			},
			dbURL: "postgres://prod:prod",
		},
		{
			name:    "successDev",
			service: "identity",
			addr:    ":8081",
			dbURL:   devDBURL + "identity",
		},
		{
			name: "errorDB",
			kvMap: map[string]string{
				"PULSE_ENV":    "prod",
				"DATABASE_URL": "",
			},
			wantErr: "DATABASE_URL",
		},
		{
			name: "errorLogLevel",
			kvMap: map[string]string{
				"LOG_LEVEL": "fake",
			},
			wantErr: "LOG_LEVEL",
		},
		{
			name: "errorShutDown",
			kvMap: map[string]string{
				"SHUTDOWN_TIMEOUT": "fake",
			},
			wantErr: "SHUTDOWN_TIMEOUT",
		},
		{
			name: "errorEnv",
			kvMap: map[string]string{
				"PULSE_ENV": "fake",
			},
			wantErr: "PULSE_ENV",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := Load(tt.service, tt.addr, func(s string) string { return tt.kvMap[s] }, DATABASE)
			if tt.wantErr == "" && err != nil {
				t.Fatalf("Got Error %s", err)
			}
			if tt.wantErr == "" {
				if tt.kvMap == nil {
					assert.Equal(t, c.Env, "dev")
				} else {
					assert.Equal(t, c.Env, "prod")
				}

				assert.Equal(t, c.DatabaseURL, tt.dbURL)
				assert.Equal(t, c.Service, tt.service)
				assert.Equal(t, c.HTTPAddr, tt.addr)
			}
			if tt.wantErr != "" {
				assert.Contains(t, err.Error(), tt.wantErr)
			}
		},
		)
	}
}

func TestLoadNeeds(t *testing.T) {
	kvMap := map[string]string{
		"PULSE_ENV": "prod",
	}
	if _, err := Load("identity", ":8081", func(s string) string { return kvMap[s] }); err != nil {
		t.Fatalf("with no need, got %v", err)
	}

	_, err := Load("identity", ":8081", func(s string) string { return kvMap[s] }, DATABASE)
	if err == nil || !strings.Contains(err.Error(),"DATABASE"){
		t.Fatalf("with no need, got %v", err)
	}
}
