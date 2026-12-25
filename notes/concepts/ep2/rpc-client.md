# `rpc.NewClient` and the shared HTTP client: quick notes

File: `internal/platform/rpc/rpc.go`. Related: [interceptors-and-request-flow.md](interceptors-and-request-flow.md)
(onion order, deadline) and [../ep1/http-server.md](../ep1/http-server.md) section 5 (h2c).

---

## 1. Transport

**What it is:** `http.Client` is a thin layer (redirects, timeout). The **Transport** under it does
the real work: opens connections, **keeps a pool of them to reuse**, and picks the protocol.

```
http.Client  → rules
  └ Transport → engine: connection pool + protocol
```

**Why not the default transport?** It doesn't speak **h2c** (HTTP/2 on plain `http://`). Our services
use h2c, so the client must opt in too. Measured: 10 calls used **10 connections** without it, **1** with it.

**Why not change `http.DefaultTransport` itself?** It's a **global used by the whole program**
(`http.Get`, libraries). Changing it changes everyone, and it's a data race. **Copy it, don't change it.**

**Why `.(*http.Transport)`?** It's declared as the interface `RoundTripper`, which has only
`RoundTrip()`. `Clone()` and `Protocols` exist only on the concrete `*http.Transport`.
⚠ If something replaced the default with another type, this **panics at startup**. That's
acceptable: it fails loudly at boot, not mid-request.

**Why `Clone()` and not `&http.Transport{}`?** The default has sensible settings (dial timeout 30s,
TLS handshake 10s, idle connections closed after 90s, proxy from the environment). An empty Transport has **none**.
> Copy the sensible defaults, change one thing.

---

## 2. Why `var httpClient = newHTTPClient()` (made once, shared)

**One client → one Transport → one connection pool for the whole process.**

- Shared: all calls to identity use **1** h2c connection. ✅
- Made per `NewClient` call: every client opens its own connections, and the h2c benefit is lost. ❌

**Is a global OK here?** Yes: it's **private**, **set once**, **never changed**. Globals are a
problem when they're exported or mutable. Tests don't need to swap it; they pass an `httptest`
URL as `baseURL`.

---

## 3. Why `NewClient` is generic

Every generated client constructor has **the same shape**; only the return type differs:
```go
func NewOrganizationServiceClient(connect.HTTPClient, string, ...connect.ClientOption) OrganizationServiceClient
```
`T` = that return type. Go works it out at the call site:
```go
orgs := rpc.NewClient(identityv1connect.NewOrganizationServiceClient, url, log) // orgs is typed, no cast
```

**Why not call the generated constructor directly?** Every caller would have to remember:
the shared client, the 3 interceptors **in order**, and the timeout. Forget the deadline once
and the gateway can choke. `NewClient` makes the right setup **the only easy way** (platform kit:
write once, every service uses it).

**Why pass the constructor function in?** So `platform/rpc` never imports any service's
generated package. **Services depend on the platform, never the other way round.** A new service
needs no change to `rpc`.

**Why generics, not `any`?** `any` means a cast at every caller (`.(OrganizationServiceClient)`),
which can panic at runtime. Generics check the type at **compile time**, for the cost of one `[T any]`.

---

## 4. Client interceptor order: `requestID → logging → deadline`

It's the onion again. **Deadline is innermost**, so logging (outside it) times the **whole wait**
and **sees `deadline_exceeded`** when the timeout fires.

---

## 5. Naming checklist (from review)

| Write | Not | Why |
| --- | --- | --- |
| `new(http.Protocols)` | `new(http.Protocols{})` | Says it directly (the second compiles in Go 1.26+, but it's roundabout) |
| `DefaultTimeout` | `DefaultTimeOut` | "Timeout" is one word in Go (`context.WithTimeout`) |
| `newHTTPClient` | `newHttpClient` | Initialisms stay upper case (`ServeHTTP`, `HTTPClient`) |
| Doc comment on `NewClient` | none | Exported, and every service calls it: say what it gives them |

---

## One line

Copy the default transport and switch on h2c, **build it once and share it** (one connection
pool), and give every service one generic `NewClient` that always adds the ID, the log line and
the deadline, without `rpc` ever importing a service.
