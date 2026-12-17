# `internal/postgres/postgres.go`: opening the connection pool

Everything discussed about `postgres.Open`: the pool settings, the author's comments,
why the ping is needed, how `MaxConnLifetime` really works, and the UTC setting.

Facts about pgx come from its docs (`go doc`) and source code, version v5.13.0 (the
version in `go.mod`). SQL examples are illustrative: Postgres was not running when they
were written. Reasons for the author's choices are my reading of the code.

```go
// Package postgres opens the connection pool a service uses to reach its own database.
package postgres

// Open connects a pool to the database at url, and checks that Postgres answers.
// The service's name shows up next to its connections in pg_stat_activity.
func Open(ctx context.Context, url, service string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	...
	cfg.MaxConns = 8
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.MaxConnIdleTime = 5 * time.Minute
	cfg.ConnConfig.ConnectTimeout = 3 * time.Second
	cfg.ConnConfig.RuntimeParams["application_name"] = service
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	...
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres: %w", err)
	}
	return pool, nil
}
```

(Above: the author's comments and code. My file has the same logic; only names, line
order and comments differ.)

---

## 1. What a pool is

A **pool** is a set of open database connections the service reuses. Opening a new
connection each time is slow: Postgres starts a new server process and checks the
password. A pool also lets many requests run at once, each borrowing a connection.

---

## 2. The settings

| Setting | What it means | Why set it |
| --- | --- | --- |
| `MaxConns = 8` | At most 8 connections at once; a 9th request waits for a free one | Postgres has a fixed limit on total connections (100 by default). Every service and every copy opens its own pool: 5 services × 3 copies × 20 = 300. Small pools stay under the limit |
| `MaxConnIdleTime = 5m` | A connection unused for 5 minutes is closed | Each Postgres connection is a whole server process using memory; this frees them after a traffic spike. pgx default: 30 minutes |
| `MaxConnLifetime = 30m` | Every connection is retired after 30 minutes and replaced | Avoids long-lived problems: server processes slowly using more memory, proxies or load balancers silently dropping old connections, a failover leaving you on the old server. pgx default: 1 hour. **Never closes a connection mid-use** (section 4) |
| `ConnectTimeout = 3s` | Opening one new connection must finish in 3 seconds | Database unreachable → quick, clear error instead of a long hang. `/readyz` gives up after 2 seconds anyway |
| `application_name = service` | Each connection tells Postgres "I'm `identity`" | Shows in `pg_stat_activity` (section 3) |
| `timezone = "UTC"` | The connection's time zone in Postgres is UTC | Every service agrees on how times are shown and which day it is (section 5) |

**Default for `MaxConns`:** the pgx docs say "the greater of 4 or runtime.NumCPU()". On a
22-thread laptop that's 22, in a 2-core container it's 4. The default changes from
machine to machine: another reason to set a fixed number.

---

## 3. The author's comments, explained

### "the connection pool a service uses to reach its own database"

**Database per service:** each service has its own database, and no service reads
another's tables. To get billing data, a service asks billing over the network. Billing
can then change its tables without breaking anyone else.

### "Open connects a pool ... and checks that Postgres answers"

Two jobs, and the second is not optional:

1. **Create the pool** with `pgxpool.NewWithConfig`.
2. **Check that Postgres answers** with `pool.Ping`.

**Why the ping:** creating the pool does **not** connect. pgx docs: "A pool returns
without waiting for any connections to be established" and "Connection errors are not
returned by NewWithConfig." With a wrong password or the database down,
`NewWithConfig` still succeeds; the problem would only show on the first real request.
The ping makes the service **fail at startup** with a clear error.

**Why `pool.Close()` before returning the ping error:** the pool runs background work
(for example the idle-connection health check). Without `Close`, that keeps running for
a pool nobody can use.

### "The service's name shows up next to its connections in pg_stat_activity"

`pg_stat_activity` is a built-in Postgres view listing every current connection:

```sql
SELECT application_name, state, query FROM pg_stat_activity;
```

With `application_name` set, each row says which service owns it ("`identity` holds 8
connections and is stuck on this query"). Without it, the column is blank and there's
no way to tell.

---

## 4. `MaxConnLifetime` never closes a connection mid-use

A connection running a query or a transaction is **never** closed because of its age.
pgx checks the age in only two places (pgx v5.13.0 source):

**a) When the code returns the connection to the pool**, `pgxpool/conn.go`,
`Release()`:

```go
// If the pool is consistently being used, we might never get to check the
// lifetime of a connection since we only check idle connections in checkConnsHealth
// so we also check the lifetime here and force a health check
if c.p.isExpired(res) {
	res.Destroy()
	...
}
```

**b) In the background health check, idle connections only**, `pgxpool/pool.go`,
`checkConnsHealth()`: it starts with `resources := p.p.AcquireAllIdle()`, so busy
connections aren't looked at.

```
0 min   connection created
...     used and returned many times
31 min  borrowed for a query (past 30 min, but in use: nothing happens)
31.5    query finishes, connection returned → too old → closed
        the next request gets a fresh connection
```

**Rule:** an old connection is retired **when it's returned or found idle**, never in
the middle of work.

---

## 5. `timezone = UTC`: what it fixes, and what still needs care

### What a `timestamptz` stores

**One moment in time.** The `timezone` setting doesn't change the moment; it changes
**how it's shown** and how Postgres answers "which day is this?".

One row, inserted at 2 a.m. India time on 17 December:

```sql
INSERT INTO events (at) VALUES ('2026-12-17 02:00:00+05:30');
```

Same row, two connections:

| | `timezone = UTC` (the services) | `timezone = Asia/Kolkata` |
| --- | --- | --- |
| `SELECT at` | `2026-12-16 20:30:00+00` | `2026-12-17 02:00:00+05:30` |
| `SELECT at::date` | **2026-12-16** | **2026-12-17** |

Same moment, different "day". The setting makes every service, on every server, use the
UTC day.

### No longer a worry

- `now()`, `now()::date`, `date_trunc('day', at)` work in UTC in every service.
- Times written without an offset (`'2026-12-16 10:00'`) mean 10:00 UTC.
- Go code passes and receives `time.Time`; the moment is correct.

### Still needs care

| Trap | Example | What to do |
| --- | --- | --- |
| **`timestamp` (without time zone) columns** | Stores a clock reading like "10:00" with no zone: nobody knows *which* 10:00 | Use `timestamptz` for real moments |
| **A customer's own "day"** | At 2 a.m. IST a customer in India wants "orders today", but the UTC day is still yesterday | `(at AT TIME ZONE 'Asia/Kolkata')::date` |
| **Other tools don't get the setting** | `psql`, migration scripts, reporting tools use their own time zone; `now()::date` may differ | Set the time zone there too, or don't depend on the "day" in scripts |
| **Times without an offset** | `'2026-12-16 10:00'` from an Indian user is read as 10:00 UTC, 5½ hours off | Include the offset (`+05:30`) or pass a `time.Time` from Go |

---

## One-line summary

`Open` builds a small, predictable pool (8 connections, idle ones closed after 5 min,
all retired after 30 min but never mid-use, 3 s to connect), labels its connections
with the service name, makes them use UTC, and pings because creating a pool doesn't
connect.
