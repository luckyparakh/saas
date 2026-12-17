package postgres

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestOpen(t *testing.T) {
	pool, err := Open(t.Context(), "postgres://pulse:pulse@localhost:5432/identity", "test")
	if err != nil {
		t.Skip("no Postgres is running on 5432, run make up")
	}
	defer pool.Close()

	assert.Equal(t, int32(8), pool.Config().MaxConns)
	assert.Equal(t, pool.Config().ConnConfig.ConnectTimeout, 3*time.Second)
	assert.Equal(t, pool.Config().ConnConfig.RuntimeParams["timezone"], "UTC")

	var db, tz, app string
	q := "SELECT current_database(), current_setting('timezone'), current_setting('application_name')"
	if err := pool.QueryRow(t.Context(), q).Scan(&db, &tz, &app); err != nil {
		t.Fatal(err)
	}

	if db != "identity" || tz != "UTC" || app != "test" {
		t.Fatalf("got database %q, tz %q, app %q", db, tz, app)
	}
}
