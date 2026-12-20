# ConnectRPC: why it exists, from first principles

> Mentor note: don't learn "ConnectRPC" as a library to memorise. Learn the **problem**
> it solves. If you can explain the problem, you can pick the right tool in any company,
> even one that doesn't use Connect.

Versions in this course (episode 2, `author/ep02:go.mod`):
`connectrpc.com/connect v1.21.1` and `google.golang.org/protobuf v1.36.12`.

---

## 1. The problem: services have to talk to each other

In episode 1 you built one service. Real systems have many, for example a gateway that
asks identity "who is this user?". The obvious way is plain HTTP and JSON, like your `/healthz`:

```
POST /users/get    body: {"id": "42"}    →    {"id": "42", "name": "Asha"}
```

That works with 2 services. With 10 services and 50 endpoints, it starts to hurt.

### Real-life example: a restaurant

Picture waiters **shouting orders** to the kitchen in their own words. One says "no
onions", another says "without onion", a new waiter says "skip the bulb thing". The cook
guesses. A wrong order is only discovered **when the customer complains**.

Hand-written HTTP and JSON between services has the same problem:

| Pain | What it looks like in practice |
| --- | --- |
| **No shared contract** | identity renames `name` to `full_name`. The gateway still reads `name`, gets `""`, and **it still compiles**. You find out in production |
| **Repeated boilerplate** | Every call needs a URL, a method, JSON encode, a status check, JSON decode and error mapping, written by hand on **both** sides for **every** endpoint |
| **Inconsistent errors** | One endpoint returns 404 + `{"error":...}`, another returns 200 + `{"ok":false}`. Every caller has to guess |
| **Weak types** | JSON has no int/float distinction and nothing checks required fields |

---

## 2. Fix part 1: write the contract once (protobuf)

The restaurant fix is a **printed order form**. The waiter ticks boxes, the cook reads the
same boxes, and nobody can invent a new way of saying "no onions".

In software, that form is a `.proto` file: the **messages** (data shapes) and the **RPCs**
(functions you can call). This example is illustrative, not the course file:

```proto
message GetUserRequest  { string id = 1; }
message GetUserResponse { string id = 1; string name = 2; }

service UserService {
  rpc GetUser(GetUserRequest) returns (GetUserResponse);
}
```

`buf` reads it and **generates Go code**: the structs, the client and the server interface.
If the contract changes, the generated code changes, and every mismatch becomes a
**compile error instead of a production bug**.

Protobuf is also a compact **binary format** on the wire. It's smaller and faster to parse
than JSON.

---

## 3. Fix part 2: something has to carry the calls (an RPC framework)

The form describes the order. Someone still has to **carry it to the kitchen and bring the
food back**. That's the job of an RPC ("Remote Procedure Call") framework: it makes calling
a function on another machine look like calling a local function.

### Option A: gRPC (the well-known one)

It's fast, mature and used everywhere. The friction:

- It **needs HTTP/2**, which some proxies, load balancers and browsers handle badly.
- You **can't just `curl` it** with JSON to debug. You need special tools such as grpcurl.
- In Go, it uses **its own server**, not the standard `net/http`, so your existing
  middleware, mux and `http.Server` setup don't plug in naturally.

### Option B: ConnectRPC (what this course uses)

Made by Buf (the company behind the `buf` tool). It keeps the protobuf contract and
generated code, but **stays close to ordinary HTTP**:

- **It's plain `net/http`.** A generated Connect handler is just an `http.Handler`. It mounts
  on the same `Server`/mux you built in episode 1, next to `/healthz`. Your
  timeouts, graceful shutdown and logging all still apply.
- **It works over HTTP/1.1 or HTTP/2.** A call is basically a `POST` to
  `/package.Service/Method`.
- **It speaks JSON or binary.** You can debug with `curl` and JSON, and use binary
  protobuf in production for speed.
- **One handler speaks three protocols:** Connect, gRPC and gRPC-Web. gRPC clients can
  still call you, so you're not locked in.
- **It has standard error codes**, such as `InvalidArgument`, `NotFound`, `AlreadyExists`,
  `Unavailable` and `DeadlineExceeded`. Every service fails the same way, and the codes map to
  HTTP status codes.

A call from one service to another then looks like a normal Go function call (illustrative):

```go
// with the `simple` option this course uses:
resp, err := client.GetUser(ctx, &GetUserRequest{Id: "42"})
// without `simple`: client.GetUser(ctx, connect.NewRequest(&GetUserRequest{Id: "42"}))
```

There's no URL building, JSON encoding or status-code parsing in your code. The
generated client does it.

> Mentor note on the trade-off: Connect is younger than gRPC and has a smaller
> ecosystem. You choose it because "it's just HTTP" makes operations and debugging
> simpler. If a company is already heavily invested in gRPC tooling, plain gRPC can be the
> better choice. Be ready to defend either.

> Rule 7 caveat: the Connect facts above came from Claude's general knowledge, not a
> fresh read of the docs. Confirm them in the official introduction:
> https://connectrpc.com/docs/introduction

---

## 4. The whole picture

```
.proto contract   →   buf generates Go code    →   ConnectRPC carries it over plain HTTP
(one source of truth)  (types, client, server)      (net/http, curl-able, standard errors)
```

Restaurant version:

```
printed order form  →  pads printed for every waiter  →  a runner carries the slip both ways
```

---

## 5. Primer: what episode 2 uses (no code, just where to focus)

| Area | What episode 2 uses | Read |
| --- | --- | --- |
| **buf** | `buf.yaml` (lint + breaking rules) and generation with two local plugins: `protoc-gen-go` (message structs) and `protoc-gen-connect-go` (client + handler). Output goes to `gen/`, which is **generated, never typed** | buf docs: "Generate code"; also see [buf-yaml.md](buf-yaml.md) |
| **RPC kind** | **Unary** only (one request → one response). There's no streaming yet, so skip the streaming pages | Connect docs: "Getting started" (Go) |
| **Handlers and clients** | A generated handler mounted on a server, and a generated client calling it | Connect docs: "Serving", "Using clients" |
| **Errors** | `connect.NewError` with a code, and reading the code back from an error | Connect docs: "Errors" |
| **Interceptors** | Interceptors on unary calls (middleware for RPCs), plus the handler option that recovers from panics | Connect docs: "Interceptors" |

---

## 6. Questions to answer yourself (be ready to defend these)

1. Why not keep hand-written JSON handlers and just share the Go structs in a common
   package? What breaks when a service is written in another language, or deploys
   at a different time?
2. Connect handlers are `http.Handler`s. Which pieces from episode 1 do you get **for free**
   because of that?
3. When would you choose plain gRPC over Connect?

---

## 7. Connect errors: why `connect.NewError` and not a plain `error`

### Short answer

You *can* return a plain Go error, and Connect sends it. But Connect can't tell **what kind of
failure** it was, so every plain error becomes **`unknown`** with **HTTP 500**.
`connect.NewError(code, err)` attaches the meaning, so the caller can react correctly.

### Real output (connect v1.21.1, scratchpad run, 2026-12-20)

```
plain Go error            → HTTP 500  {"code":"unknown","message":"slug is already taken"}         client: unknown
connect.NewError(AlreadyExists, …)
                          → HTTP 409  {"code":"already_exists","message":"slug is already taken"}  client: already_exists
plain, wrapped DB error   → HTTP 500  {"code":"unknown","message":"insert org: pq: connection refused to 10.0.0.5"}
```

Look at the last line: a plain error's **message goes to the client as it is**, internal
details included.

### First principles: why a Go error isn't enough

A Go `error` is **a string plus a type that exists inside your process**. When it crosses the network:

1. **The type disappears.** The caller is another program (the gateway, a browser, a Python
   script) and can't run `errors.Is(err, identity.ErrSlugTaken)`. That sentinel only exists in *your* binary.
2. **Only bytes arrive.** The caller needs a **shared vocabulary** to decide what to do.

Real-life example: a doctor's note in their own words ("patient seems off") means little to
another hospital. A **standard diagnosis code** means the same thing everywhere. Connect codes are
that vocabulary, and they're the same codes gRPC uses.

The code tells the caller **what to do next**:

| Code | HTTP | Caller's reaction |
| --- | --- | --- |
| `invalid_argument` | 400 | Fix the request. Retrying won't help |
| `not_found` | 404 | Show "doesn't exist" |
| `already_exists` | 409 | Ask for a different slug |
| `unavailable` | 503 | **Retry** later |
| `unknown` / `internal` | 500 | The server broke. Alert someone |

Without codes, a user who picks a taken slug gets a **500**. The UI shows "server error", the
on-call engineer gets alerted for user input, and nobody tells the user to choose another slug.

### Where the translation happens: at the edge

- **The store speaks Go**: `ErrSlugTaken`, `ErrNotFound`. It knows nothing about HTTP or Connect,
  so a Postgres store can return the same errors later.
- **The handler translates** domain errors into Connect codes (`invalid()` for input
  problems, `coded()` for store errors). It's like a receptionist translating the back
  office's jargon into words the customer understands.

Rule of thumb: **domain errors inside, protocol codes at the boundary.** And decide on purpose
what an *unexpected* error shows the caller, because the default passes its message through.
