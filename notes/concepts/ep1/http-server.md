# `internal/server/server.go`: running and stopping the HTTP server

Everything discussed about `Server.Run`: the timeouts, `ErrorLog`, the error channel
with a buffer of 1, and how `Shutdown` behaves.

All outputs below are real, from small programs run with Go 1.26.0 on Windows. Reasons
for the author's choices are my reading of the code, not the author's words.

```go
func (s *Server) Run(ctx context.Context, addr string, grace time.Duration) error {
	srv := http.Server{
		Handler:           s,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(s.log.Handler(), slog.LevelWarn),
	}
	l, err := net.Listen("tcp", addr)
	...
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(l) }()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}

	newCtx, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()
	if err := srv.Shutdown(newCtx); err != nil {
		return err
	}
	return nil
}
```

---

## 1. The timeouts, along the life of one request

All four protect the server from **slow or stuck clients**, each at a different stage.

```
 connect
   │
   ├─ 1. read headers ─────┐  ReadHeaderTimeout (5s)
   │                       │
   ├─ 2. read body ────────┤  ReadTimeout (10s): covers stages 1 and 2
   │                       │
   ├─ 3. handler runs  ────┐
   ├─ 4. write response ───┤  WriteTimeout (30s): starts once headers are read, covers 2 to 4
   │
   ├─ 5. idle, waiting for the next request ── IdleTimeout (2min)
   │
   └─ next request (back to 1) or the connection is closed
```

| Setting | Measures | Protects against | When it fires |
| --- | --- | --- | --- |
| **ReadHeaderTimeout** (5s) | Time to receive the **headers** | A client sending headers very slowly to hold a connection ("slowloris"); many of them could use up the server | Connection closed |
| **ReadTimeout** (10s) | Time to receive the **whole request**, headers and body | A client uploading the body extremely slowly | Reading fails, connection closed |
| **WriteTimeout** (30s) | From headers read until the **response is fully written**, so it includes the handler's running time | Hanging handlers, clients reading the response too slowly | Writes fail; the client usually gets a closed connection, not a response. **The handler is not stopped**, only its writes fail |
| **IdleTimeout** (2min) | Time a kept-alive connection may sit **idle** between requests | Thousands of idle connections using memory and file handles | Idle connection closed; the client opens a new one next time |

Real run, ReadHeaderTimeout 1s, client sends half a header then goes quiet:

```
[0.0s] client: sent half a header, now silent
[1.0s] client: server closed the connection (read 0 bytes, err=<nil>)
```

**Why both ReadTimeout and ReadHeaderTimeout?** Headers are tiny, so a tight limit (5s)
catches suspicious clients; the whole request, including the body, gets a looser limit
(10s). Go docs: "It is valid to use them both", and most users prefer
ReadHeaderTimeout because ReadTimeout applies one limit to every handler.

**Mistake I made:** typed `IdleTimeout: 2 * time.Second` instead of `2 * time.Minute`.
It works, but keep-alive connections close after 2 idle seconds, so clients keep
reconnecting.

---

## 2. `ErrorLog`: where the server's own messages go

`http.Server` has internal messages: panics it recovered from in handlers, errors
accepting connections, broken TLS handshakes. **`ErrorLog` decides where they go.**

Real run, a handler that panics:

**Without ErrorLog** (Go's old `log` package, plain text to stderr):
```
2026/12/16 18:57:28 http: panic serving 127.0.0.1:63338: boom
```

**With `ErrorLog: slog.NewLogLogger(s.log.Handler(), slog.LevelWarn)`:**
```
{"time":"2026-12-16T18:57:28.5691209+05:30","level":"WARN","msg":"http: panic serving 127.0.0.1:58370: boom\n...","service":"identity"}
```

- **`slog.NewLogLogger`** wraps a slog handler in the old `*log.Logger` type, the only
  type `ErrorLog` accepts.
- **`s.log.Handler()`** sends them through the **same handler** as all other logs: JSON,
  with the `service` field, and the UTC time from `logs.New`.
- **`slog.LevelWarn`** marks them as warnings, to filter or alert on.

**Why it matters:** without it, logs mix JSON and plain text. Tools that parse JSON
garble or drop the plain lines, and those are the important ones, like panics.

---

## 3. Why `errc` has a buffer of 1

Line 101's `select` reads `errc` **only while it is waiting**. Once it picks
`ctx.Done()`, nothing reads `errc` again.

**Path A: `Serve` fails first**
```
select waiting → Serve returns error → errc <- err → select receives it ✓
```
Buffer doesn't matter: someone is listening.

**Path B: shutdown first** (the normal way the service stops)
```
ctx done → select picks ctx.Done() → Shutdown() → Serve returns ErrServerClosed
         → goroutine does errc <- err ... nobody is listening any more
```

- **Unbuffered:** the send waits for a receiver that never comes. The goroutine is
  **stuck forever** (goroutine leak).
- **Buffer of 1:** the error drops into the buffer, the goroutine exits. The error is
  never read, which is fine: `ErrServerClosed` is expected.

Real run, a copy of `Run` called 100 times on the shutdown path:

```
buffer 0: 100 runs, goroutines left behind: 100
buffer 1: 100 runs, goroutines left behind: 0
```

In production one leak dies with the process; in **tests** that call `Run` many times,
leaks pile up and leak checkers flag them.

**Pattern:** when a goroutine sends exactly one result and the receiver might stop
listening, give the channel a buffer of 1.

---

## 4. How `Shutdown` behaves

**It does not wait for the full timeout.** The grace period is a *maximum*: Shutdown
returns as soon as in-flight requests finish, and errors only if time runs out first.

### Steps (from `go doc net/http.Server.Shutdown`)

1. **Stop accepting** new connections (close the listener). New requests are refused.
2. **Close idle connections** (kept-alive, not handling a request).
3. **Wait** for busy connections to finish, checking repeatedly.
4. **Return** `nil` if all finished in time, or the context's error if it ended first.

`Serve` returns `http: Server closed` (`ErrServerClosed`) the moment Shutdown starts.

### Real runs

**1. No requests in flight:** returns at once.
```
[0.0s] main: calling Shutdown (grace 3s)
[0.0s] main: Shutdown returned: <nil>
```

**2. Request finishes inside grace** (work 1s, grace 3s): waits for it, returns `nil`.
```
[0.2s] main: calling Shutdown (grace 3s)
[1.0s] handler: finished, writing 200
[1.0s] client: got 200 "done"
[1.3s] main: Shutdown returned: <nil>
```
Returned at 1.3s, not 3s. The 0.3s gap is Shutdown's checking interval.

**3. Request longer than grace** (work 3s, grace 1s): gives up, returns an error.
```
[0.2s] main: calling Shutdown (grace 1s)
[1.2s] main: Shutdown returned: context deadline exceeded
[3.0s] handler: finished, writing 200
[3.0s] client: got 200 "done"
```
**Shutdown does not kill the request**, it only stops waiting. Here it finished because
the test program kept running. In the service, `Run` returns the error, the program
exits, and **that request is cut off**.

**4. Already-cancelled context:** returns at once, no grace at all.
```
[0.2s] main: calling Shutdown (grace 0s)
[0.2s] main: Shutdown returned: context canceled
```

**In every case:** new requests after Shutdown starts are refused (Windows: "target
machine actively refused it").

### When does Shutdown return an error?

| Case | Returns |
| --- | --- |
| Context ends before everything finishes | `context deadline exceeded` / `context canceled` |
| Closing the listener fails | That error (rare) |
| Everything finishes in time | `nil` |

**Not an error:** anything inside handlers (500s, failures, clients disconnecting).
Shutdown reports whether the server *stopped* cleanly, not whether requests
*succeeded*.

**Not covered:** WebSockets and other "hijacked" connections. Shutdown doesn't wait for
them; they must be stopped separately (see `Server.RegisterOnShutdown`).

### Why `context.Background()` and not `ctx`

By the time Shutdown is called, `ctx` is **already cancelled** (that's how the code got
past the `select`). Passing it would be run 4: no grace at all. So a fresh context with
the grace period is made from `context.Background()`.

**Analogy:** closing a shop. Lock the front door (no new customers), ask browsers to
leave, wait for customers at the till. The grace period is the watch. When it runs out,
announce "time's up" (the error), but nobody is thrown out: they're only cut off when
the building closes (the program exits).

---

## One-line summary

Timeouts cap each stage of a request so slow clients can't hold the server; `ErrorLog`
keeps the server's own messages in the same JSON logs; the buffer of 1 lets the `Serve`
goroutine exit when nobody listens; and `Shutdown` refuses new requests, waits for
in-flight ones up to the grace period, returns `nil` or the context's error, and never
kills requests itself.

---

## 5. Added in episode 2: HTTP/2 without TLS (h2c)

```go
protocol := new(http.Protocols)
protocol.SetHTTP1(true)            // curl, .http files, Connect over HTTP/1.1 keep working
protocol.SetUnencryptedHTTP2(true) // h2c: HTTP/2 on plain http://
srv := http.Server{ Protocols: protocol, ... }
```

### Real measurement (Go 1.27.1, scratchpad, 2026-12-24)

A server that answers every call after 200 ms, one warm-up call, then **10 calls at once**:

```
HTTP/1.1 client:             10 TCP connections   took 220ms
h2c client (HTTP/2, no TLS):  1 TCP connection    took 230ms
```

The speed is the same, but **1 connection instead of 10**. Without the warm-up, h2c also opened 10, because
all calls started before any connection existed. Once a connection is open, HTTP/2 reuses it.

### HTTP/1.1 vs HTTP/2

- **HTTP/1.1** is a single-lane road: **one call at a time per connection**. Ten calls at once
  need ten connections, each with a handshake, memory, and a slot in the server's limits.
- **HTTP/2** is a motorway with one entrance: each call becomes small numbered **frames** (a stream
  ID per call), and frames from many calls take turns on **one connection** (*multiplexing*).
  It also compresses headers and allows streams in both directions.

```
HTTP/1.1  conn1: [call A..........]
          conn2: [call B..........]        ← 10 calls = 10 connections
HTTP/2    conn1: [A1][B1][C1][A2][C2][B2]  ← 10 calls, 1 connection, interleaved
```

It's **many calls on one connection**, not "on one port". A port is just an address; even
HTTP/1.1 serves many connections on one port.

### Why gRPC requires HTTP/2

1. **Streams:** client, server and bidirectional streaming need both sides sending at once on one call.
2. **Trailers:** gRPC sends the call's status (`grpc-status`) *after* the body, in trailing
   headers. HTTP/1.1 tooling handles trailers poorly. *(From memory, not checked against the gRPC docs.)*

So a **gRPC client only speaks HTTP/2**. The **Connect protocol** also works over HTTP/1.1 for unary
calls (status in the normal HTTP code), which is why `SetHTTP1(true)` stays on.

### h2 vs h2c

| Name | Meaning |
| --- | --- |
| **h2** | HTTP/2 inside TLS (encrypted). What browsers use |
| **h2c** | HTTP/2 over cleartext TCP: no TLS |

- **By default, Go only speaks HTTP/2 over TLS.** Plain `http://` gets HTTP/1.1. `SetUnencryptedHTTP2(true)`
  turns h2c on (`go doc`: "adds or removes unencrypted HTTP/2"). Before `http.Protocols`
  (Go 1.24, from memory) this needed the `x/net/http2/h2c` wrapper.
- **The client must opt in too.** A client without `SetUnencryptedHTTP2(true)` on its transport
  speaks HTTP/1.1 even to an h2c server (the "HTTP/1.1 client" line above).
- **Browsers never use h2c.** It's only for service-to-service traffic.

### Why no TLS inside, and the trade-off

The usual reasoning: TLS ends **at the edge** (the gateway or load balancer handles HTTPS from the
internet), and services talk plainly inside the private network. That's simpler, with no
certificates per service.

**The trade-off:** anyone *inside* the network can read the traffic. Zero-trust setups encrypt
service-to-service traffic too, usually with **mTLS** from a service mesh (Istio, Linkerd), with no
application code change. Say this trade-off out loud in design reviews.

**In one line:** h2c lets our services use HTTP/2 (many calls on one connection, and gRPC
clients can connect) over plain `http://` inside the private network, while HTTP/1.1 stays on
for curl and simple clients.
