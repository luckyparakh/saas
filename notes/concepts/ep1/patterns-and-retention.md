# Episode 1: the patterns, and questions to keep them

> Mentor note: you won't remember the code. You *will* remember patterns, if you can say
> for each one **what it is, why it exists and what breaks without it**. That's the test
> for every row below. If you can't fill all three from memory, that pattern isn't yours yet.

Source: `author/ep01` (finished episode), your slides in this folder, and your break log in
[learningAndBreakTest.md](learningAndBreakTest.md). Anything that is my reading rather than
the author's stated reason is marked *(inference)*. The video is the source for his reasons.

Deep dives already written: [http-server.md](http-server.md) ·
[slog-replaceattr.md](slog-replaceattr.md) · [make-run-exec.md](make-run-exec.md) ·
[two-planes-and-admin-access.md](two-planes-and-admin-access.md) ·
[../postgres-pool.md](../postgres-pool.md) · [../compare-with-author.md](../compare-with-author.md)

---

## Part A: the patterns

### A1. Architecture

| # | Pattern | What | Why | Breaks without it |
| --- | --- | --- | --- | --- |
| 1 | **Two planes, one public door** | The application plane serves customers; the control plane runs the business. Only the gateway is public | One place for auth, rate limits and TLS. Internal services aren't exposed to the internet | Every service has to defend itself separately, and the attack surface grows with each one |
| 2 | **Admin out of band** | Staff reach admin through a VPN, an IP allowlist or an identity-aware proxy, not through the public gateway | A bug in the public path can't become a path to admin powers | A customer-facing flaw leads straight to staff-only actions |
| 3 | **A database per service** | Each service owns its data; others ask it through its API | Services deploy and change their schemas independently | One schema change breaks three teams. Effectively a distributed monolith |
| 4 | **A platform kit, written once** | `internal/platform/{config,logs,server,postgres}` is used by every service (slide 7) | Every service starts, logs, checks health and stops **the same way** | N services, each solving shutdown and health slightly differently, and each wrong differently |
| 5 | **`internal/` as a wall** | Go only lets code rooted at `internal/`'s parent import it | The kit is shared inside the repo but isn't a public API anyone else can depend on | Outside code imports your internals, and you can never change them |

### A2. Process lifecycle

| # | Pattern | What | Why | Breaks without it |
| --- | --- | --- | --- | --- |
| 6 | **A tiny `main`, a real `run() error`** | `main` only prints the error and exits 1. All the work and every `defer` lives in `run` | **`os.Exit` skips deferred calls.** Returning errors from `run` lets `defer db.Close()` actually run. It's also one exit path, which is easy to test *(inference)* | An `os.Exit` or `log.Fatal` deep in setup skips cleanup: the pool isn't closed and logs aren't flushed |
| 7 | **The signal becomes a context** | `signal.NotifyContext(ctx, os.Interrupt, SIGTERM)` turns Ctrl+C or a deploy into `ctx.Done()` | One cancellation signal flows down to everything that takes `ctx`. No global "shutting down" flag | Every component needs its own signal handling, or the process just dies mid-request |
| 8 | **Graceful shutdown** | Stop accepting → let in-flight requests finish within `grace` (10s) → then close the pool (slide 8) | "Nobody gets a connection reset in the middle of a request" (slide 8) | Every deploy cuts off live requests |
| 9 | **Teardown follows `defer` order** | `run` defers `stop()`, then `db.Close()`. `srv.Run` returns only after draining, then `db.Close` runs (LIFO) | The pool must outlive the requests that use it | Closing the pool first makes in-flight requests fail during shutdown |
| 10 | **A fresh context for shutdown** | `context.WithTimeout(context.Background(), grace)`, not the cancelled `ctx` | `ctx` is **already cancelled** at that point. Using it would give zero grace | Shutdown returns immediately with `context canceled`, and requests are cut off |
| 11 | **Goroutine + `chan error` with buffer 1 + `select`** | `Serve` runs in a goroutine and sends its error; `select` waits for either that error or `ctx.Done()` | With buffer 1 the sender never blocks, even if nobody reads (you demonstrated 100 leaked goroutines with buffer 0 and none with buffer 1) | A goroutine leaks each time the shutdown path wins the `select` |
| 12 | **`net.Listen`, then `Serve(ln)`** | Bind the port first, log `ln.Addr()`, then serve | A port conflict fails **immediately and clearly**. With `:0` you can log the port actually chosen *(inference about intent)* | `ListenAndServe` hides the real address and makes `:0` useless in tests |

### A3. Configuration and dependencies

| # | Pattern | What | Why | Breaks without it |
| --- | --- | --- | --- | --- |
| 13 | **Config read once, typed, at startup** | `Load` turns environment strings into `slog.Level`, `time.Duration` and so on, once | Bad config fails at **boot**, not at 3 a.m. on the first request that reads it | `os.Getenv` scattered through the code means typos discovered in production |
| 14 | **Lenient on a laptop, strict in prod** | Dev defaults the database URL. In prod it's *required*. An unknown `PULSE_ENV` is an error | Zero setup for developers, and no silently wrong defaults in production | Prod quietly connects to `localhost`, or a developer needs 10 environment variables to start |
| 15 | **Report every config error at once** | Collect errors into a slice, `errors.Join(errs...)` (nil if there are none) | Fix everything in one restart, not one per restart | Fix, restart, next error, restart… |
| 16 | **Inject side effects** | `getenv func(string) string`, `io.Writer` for logs, `Check func(ctx) error` | Tests pass fakes: a map for the environment, a buffer for logs, `up`/`down` funcs for checks. No globals, so tests can run in parallel (`t.Setenv` can't) | Tests touch the real environment, can't run in parallel, and need real infrastructure |
| 17 | **Function types as plug points** | `type Check func(ctx) error`, and `db.Ping` fits as a *method value* | Any dependency becomes a readiness check with no interface or adapter | The server must know about Postgres, NATS and so on: tight coupling |

### A4. Observability and health

| # | Pattern | What | Why | Breaks without it |
| --- | --- | --- | --- | --- |
| 18 | **Structured JSON logs to stdout** | `slog` JSON handler. `With("service", …)` stamps every line | Machines parse it; the platform collects stdout. The app doesn't manage log files *(general practice)* | Grepping free text across N services, with no way to filter by service |
| 19 | **Normalise at the handler** | `ReplaceAttr` forces UTC and a fixed millisecond format, and can shorten `source` | Every line from every service sorts and compares the same way | Mixed time zones and variable-width timestamps make incidents hard to line up |
| 20 | **Route library logs into slog** | `ErrorLog: slog.NewLogLogger(handler, LevelWarn)` | `net/http`'s own complaints (TLS errors, panics) become JSON with `service` too | Plain-text lines in the middle of your JSON stream, which break parsers |
| 21 | **Liveness ≠ readiness** | `/healthz` checks **nothing**, on purpose. `/readyz` runs every check | Liveness means "restart me?"; readiness means "send me traffic?". Your break test proved it: Postgres down gave **healthz 200, readyz 503** | If healthz checked Postgres, a database outage would restart *every* pod in a loop and make the outage worse *(general practice)* |
| 22 | **Readiness is bounded and honest** | All checks share a 2s timeout, return 503 and say **which** dependency is down, plus a WARN log | A hanging dependency can't hang the probe, and the on-call engineer sees the cause in the response | A probe that hangs forever, or a 503 with no hint why |

### A5. HTTP server hardening

| # | Pattern | What | Why | Breaks without it |
| --- | --- | --- | --- | --- |
| 23 | **Every server timeout set** | ReadHeader 5s, Read 10s, Write 30s, Idle 2m | Slow or idle clients can't hold connections forever (you watched ReadHeaderTimeout close a connection at 1.0s in the demo) | Slowloris: a few slow clients use up all your connections. Go's defaults are *no timeout* |
| 24 | **The server is itself an `http.Handler`** | `Server.ServeHTTP` forwards to the mux | Tests call `srv.ServeHTTP(rec, req)` with no network. Wrapping rather than embedding keeps the mux private *(inference)* | Tests need real ports, or the mux's whole API leaks out |

### A6. Database access

| # | Pattern | What | Why | Breaks without it |
| --- | --- | --- | --- | --- |
| 25 | **A bounded pool** | `MaxConns 8`, lifetime 30m, idle 5m, connect timeout 3s | Postgres has a hard connection limit shared by every service. Lifetimes rotate connections *(the reasons are in postgres-pool.md)* | One busy service uses up the database for everyone. Stale connections pile up |
| 26 | **Label your connections** | `application_name = service` | `pg_stat_activity` shows *who* is holding connections or running slow queries | "Who owns these 200 connections?" during an incident |
| 27 | **Pin the session time zone to UTC** | `timezone = UTC` | `timestamptz` text output and `now()::date` don't depend on server settings | Dates shift by the server's time zone, and "today" means different things |
| 28 | **Open, then ping, then clean up on failure** | `NewWithConfig` doesn't connect, so `Ping` proves Postgres answers. If the ping fails, `pool.Close()` first | Fail at **startup**, not on the first customer request, and don't leak the pool's background work | The service starts "fine" and fails on its first real query |
| 29 | **Wrap errors with context** | `fmt.Errorf("database url: %w", err)` | The message says *where* it failed, and `%w` keeps `errors.Is`/`As` working | A bare `invalid port` with no clue which setting caused it |

### A7. Testing

| # | Pattern | What | Why | Breaks without it |
| --- | --- | --- | --- | --- |
| 30 | **Table-driven tests + `t.Run`** | One loop, named cases, and the expected error matched by substring | Adding a case is one line, and failures name the case | Copy-pasted test functions that drift apart |
| 31 | **Fakes, not mocks** | A map for getenv, `up`/`down` funcs for checks | Plain Go and readable. Possible *because of* #16 | A mocking framework for something a one-line function does |
| 32 | **`httptest` + port `:0`** | A recorder for handler tests; `localhost:0` for real-server tests | Fast and parallel-safe, with no port clashes | Flaky tests fighting over port 8081 |
| 33 | **Integration tests skip without infrastructure** | `TestOpen` skips and **says why** if Postgres is absent | `go test ./...` works on any laptop | ⚠ The flip side: **green doesn't mean tested.** Always run `make up` before trusting `make test` |
| 34 | **Assert the effect, not the call** | `TestOpen` queries `current_setting('TimeZone')` and `application_name` | It proves the settings **reached Postgres**, not just that the code set a field | A test passes while the setting is silently ignored |

### A8. Local developer experience

| # | Pattern | What | Why | Breaks without it |
| --- | --- | --- | --- | --- |
| 35 | **Compose for dependencies, a healthcheck plus `up --wait`** | `make up` returns only when `pg_isready -h localhost` passes | Tests and services never race a Postgres that is still starting. `-h localhost` forces TCP, so the temporary *init* server, which listens only on a Unix socket, doesn't count as ready | "Connection refused" for the first few seconds after `make up` |
| 36 | **`init.sql` runs once** | It runs only when the data folder is empty | It sets up databases on a clean start | A new database added later needs `make down` (`-v` wipes the volume), or a manual `CREATE DATABASE` |
| 37 | **One server locally, many in prod** | A laptop runs one Postgres with a database per service | Cheap locally, and the same isolation boundary (the database) as production | — |
| 38 | **Make as the front door** | `up`/`down`/`test`/`run-%`. `run-%` builds and then `exec`s | Same commands for everyone. `exec` means Ctrl+C reaches the **service**, which shuts down cleanly | `go run` sits between the signal and the service, and Make reports an error |

---

## Part B: retention questions

How to use these: answer **out loud or on paper first**, then open the answer.
Schedule: day 1, day 3, day 7, day 21. Tick a question only when you answer it
**without hesitating**. Anything you miss twice goes into the next rebuild.

### B1. Recall (what)

**1.** Name the four platform-kit packages and what each gives a service.
<details><summary>Answer</summary>config (typed settings), logs (JSON lines), server (health checks and graceful shutdown), postgres (a pool). Written once in <code>internal/platform</code> and used by every service.</details>

**2.** What's the order of a graceful shutdown?
<details><summary>Answer</summary>SIGTERM or Ctrl+C → stop accepting (close the listener) → let in-flight requests finish, up to the grace period (10s) → close the pool.</details>

**3.** List the four `http.Server` timeouts, their values, and the attack or failure each one prevents.
<details><summary>Answer</summary>ReadHeaderTimeout 5s (slowloris on headers), ReadTimeout 10s (slow body upload), WriteTimeout 30s (a handler or slow reader holding the connection), IdleTimeout 2m (keep-alive connections piling up).</details>

**4.** Which pool settings did we set, and with what values?
<details><summary>Answer</summary>MaxConns 8, MaxConnLifetime 30m, MaxConnIdleTime 5m, ConnectTimeout 3s, application_name = service, timezone = UTC.</details>

### B2. Why

**5.** Why does `main` only call `run()` and exit, instead of doing the work itself?
<details><summary>Answer</summary><code>os.Exit</code> (and <code>log.Fatal</code>) skip deferred calls. With the work in <code>run() error</code>, every <code>defer</code> (closing the pool, stopping the signal handler) runs before the single exit point in <code>main</code>.</details>

**6.** Why does `Load` take `getenv func(string) string` instead of calling `os.Getenv`?
<details><summary>Answer</summary>Tests pass a map-backed function: no real environment, no globals, so they're safe in parallel. <code>t.Setenv</code> changes the whole process and can't be used in parallel tests.</details>

**7.** Why does `/healthz` deliberately check nothing?
<details><summary>Answer</summary>It answers "is the process alive, should I be restarted?". If it checked Postgres, a database outage would make the orchestrator restart every pod, which doesn't fix the database and adds a restart storm on top. "Can I serve right now?" belongs to <code>/readyz</code>.</details>

**8.** Why does the shutdown use `context.Background()` and not the `ctx` passed to `Run`?
<details><summary>Answer</summary>By then <code>ctx</code> is already cancelled, because that's what triggered the shutdown. A deadline derived from it is already past, so <code>Shutdown</code> would return <code>context canceled</code> at once with zero grace.</details>

**9.** Why does `errc` have a buffer of 1?
<details><summary>Answer</summary>If shutdown wins the <code>select</code>, nobody reads <code>errc</code> later. When <code>Serve</code> returns, an unbuffered send would block forever and leak the goroutine. With a buffer of 1, the one send always completes.</details>

**10.** Why `Ping` right after `NewWithConfig`, and why `pool.Close()` when the ping fails?
<details><summary>Answer</summary><code>NewWithConfig</code> doesn't connect, so without a ping a bad URL or a database that isn't running only shows up on the first real query. Closing the pool on failure releases what it started (its background health checking) instead of leaking it.</details>

**11.** Why collect config errors with `errors.Join` instead of returning on the first one?
<details><summary>Answer</summary>The operator sees every problem in one boot and fixes them all at once. <code>errors.Join</code> of no errors is <code>nil</code>, so the success path needs no special case.</details>

**12.** Why `-h localhost` in the `pg_isready` healthcheck?
<details><summary>Answer</summary>While running <code>init.sql</code>, the image starts a temporary server with <code>listen_addresses=''</code>: a Unix socket only, no TCP. Without <code>-h</code>, <code>pg_isready</code> uses the socket and reports "ready" during init. With <code>-h localhost</code> it uses TCP, which only the real server listens on. (<code>-U</code>/<code>-d</code> just reduce log noise.)</details>

**13.** Why does `run-%` build and then `exec`, instead of `go run`?
<details><summary>Answer</summary><code>exec</code> replaces the shell with the service, so Ctrl+C goes straight to the service, which shuts down gracefully. <code>go run</code> is a parent process in between; its exit status isn't the program's, and Make reports an error.</details>

### B3. What breaks? (predict, then explain)

**14.** Postgres stops while identity is running. What do `/healthz` and `/readyz` return, and what appears in the logs?
<details><summary>Answer</summary>healthz 200; readyz 503 with <code>{"postgres":"down"}</code>; a WARN "not ready" line with the dial error. (Your break test confirmed this.) After <code>docker compose start postgres</code>, readyz returns 200 again with no restart, because the pool reconnects.</details>

**15.** You change `make(chan error, 1)` to `make(chan error)`. Do the tests fail? What actually goes wrong?
<details><summary>Answer</summary>Usually nothing visible fails. The bug is a goroutine blocked forever on the send after shutdown, a silent leak. You saw it as 100 leaked goroutines in the demo. Lesson: some bugs only show up as resource growth, not test failures.</details>

**16.** A request takes 15 seconds and SIGTERM arrives in the middle of it, with a 10s grace. What happens to the request, and what does `Run` return?
<details><summary>Answer</summary><code>Shutdown</code> gives up after 10s and returns <code>context deadline exceeded</code>, so <code>Run</code> returns that error. In your demo the handler still ran to completion, because Shutdown doesn't kill running handlers, but the process may exit before the client gets the response.</details>

**17.** You set `PULSE_ENV=prod` and forget `DATABASE_URL`. When do you find out?
<details><summary>Answer</summary>At boot: <code>Load</code> returns "DATABASE_URL is required in prod" and the process exits 1. Not on the first request.</details>

**18.** You add `CREATE DATABASE monitor;` to `init.sql` and run `make up`. Does `monitor` exist?
<details><summary>Answer</summary>Not if the volume already has data: init scripts run only on an empty data folder. <code>make down</code> (which uses <code>-v</code>) then <code>make up</code> recreates it, or create the database by hand.</details>

**19.** `make test` is all green, but you never ran `make up`. What have you proven about the Postgres code?
<details><summary>Answer</summary>Nothing. <code>TestOpen</code> skipped. Use <code>go test -v</code> to see <code>SKIP</code>, and <code>-count=1</code> so a cached result doesn't fool you.</details>

**20.** Someone replaces `return err` in `run()` with `log.Fatal(err)` when `Open` fails. What do you lose?
<details><summary>Answer</summary><code>log.Fatal</code> calls <code>os.Exit</code>, so the deferred calls already registered in <code>run</code> (<code>stop()</code>) never run. It's harmless at that exact point, but the habit is dangerous later, when the pool or other resources are open, and the error isn't JSON-logged consistently.</details>

### B4. Design: defend it ("why not do it another way?")

**21.** Why not put admin behind the public gateway with a role check?
<details><summary>Answer</summary>Then a single bug in the public path (authentication bypass, routing mistake, SSRF) puts admin within reach of the internet. Out of band (VPN or identity-aware proxy) means an attacker must first get onto the private network. That's defence in depth.</details>

**22.** Why not one shared database for all services? It would be simpler.
<details><summary>Answer</summary>Shared tables become a hidden contract: one service's migration breaks another, and teams can't deploy independently. Locally we still use one Postgres <em>server</em> for cost, but each service gets its own <em>database</em>, the same boundary as prod.</details>

**23.** Why not read `os.Getenv` wherever a setting is needed?
<details><summary>Answer</summary>Typos and bad values surface late (on the first request that reads them), parsing is duplicated, tests need the real environment, and nobody can see in one place what the service needs. One typed <code>Load</code> at boot fixes all of that.</details>

**24.** Why not let `/readyz` run checks with no timeout? They're just pings.
<details><summary>Answer</summary>A dependency that hangs (a network black hole) would hang the probe. The orchestrator's probe times out with no explanation, and requests pile up. A 2s bound turns "hang" into a clear 503 that says <code>down</code>.</details>

**25.** Why not use `ListenAndServe` instead of `net.Listen` + `Serve`?
<details><summary>Answer</summary>Separate listening fails fast on a port conflict, before the server goroutine starts, and gives you <code>ln.Addr()</code>: the real port when using <code>:0</code>, worth logging and needed in tests.</details>

### B5. Transfer (no code from the course, just apply the patterns)

**26.** A new service, `monitor`, needs NATS. What do you add so `/readyz` reflects NATS, without changing the `server` package?
<details><summary>Answer</summary>A function matching <code>Check</code> (for example, one that asks the NATS client whether it's connected), registered with <code>srv.AddCheck("nats", …)</code>. That's pattern #17. The server stays unaware of NATS.</details>

**27.** Your service starts a background worker goroutine. How do you make it stop cleanly on Ctrl+C?
<details><summary>Answer</summary>Pass it the same signal-derived <code>ctx</code>, have it exit on <code>ctx.Done()</code>, and wait for it (with a WaitGroup or an error channel) before closing the resources it uses, in <code>defer</code> order.</details>

**28.** During the 10s grace period, you press Ctrl+C a second time. With the code as written, what happens? How would you make a second Ctrl+C force-quit?
<details><summary>Answer</summary>The signal is still captured by <code>NotifyContext</code> until <code>stop()</code> runs (it's deferred), so the second Ctrl+C is swallowed and the graceful shutdown continues. Calling <code>stop()</code> as soon as <code>ctx.Done()</code> fires restores the default behaviour, so a second Ctrl+C kills the process. <em>(From the os/signal docs; not run in this repo. Try it as a break test.)</em></details>

**29.** Production logs show a timestamp 5½ hours off. Which pattern was skipped, and where would you fix it?
<details><summary>Answer</summary>UTC normalisation, #19: <code>.UTC()</code> in <code>ReplaceAttr</code> before formatting. Or #27 if the bad times come from Postgres sessions rather than the logger.</details>

**30.** You're the on-call engineer. Postgres hits "too many connections". Which two episode 1 patterns help you find the culprit and limit the damage?
<details><summary>Answer</summary>#26 <code>application_name</code>: <code>SELECT application_name, count(*) FROM pg_stat_activity GROUP BY 1</code> shows which service holds the connections. #25 <code>MaxConns</code>: each service's pool is capped, so one service can't use up the server's limit on its own.</details>

---

## Part C: self-check before the episode 4 checkpoint

The episode 4 checkpoint (CLAUDE.md) is a 45-minute **closed-book rewrite** plus drawing the
services from memory. From episode 1, you should be able to write without looking:

- [ ] `run() error` with signal context, `defer` order and the pool opened after config and logs
- [ ] `Server.Run`: listen, goroutine + `errc`, `select`, shutdown with a fresh context
- [ ] `readyz` with a shared timeout and per-check status
- [ ] `config.Load` with injected getenv, dev/prod rules and `errors.Join`
- [ ] Draw: gateway → services → their databases, admin outside the gateway
