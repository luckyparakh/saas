# Interceptors and how a request ID travels

File: `internal/platform/rpc/interceptors.go` (+ `requestid.go`).
The short Q&A on the key type is in [request-id.md](request-id.md); this note is the bigger picture.

> Mentor note: if you remember one sentence, make it this: **the header carries the ID
> *between* processes, `ctx` carries it *inside* one process, and the interceptor is the
> doorway that copies it from one to the other.**

---

## 1. The words, in one line each

| Word | Plain meaning | In your code |
| --- | --- | --- |
| **Handler** | The function that does the real work for a request | `Handler.CreateOrganization` in `internal/identity/handler.go` |
| **Interceptor** | Code that runs *around* the handler, before and after, for every call | `requestID()` in `interceptors.go` |
| **`next`** | "Whatever comes after me": usually the handler | the `next` parameter on line 11 |
| **ctx** | A bag of values for **one request, inside one process** | `RequestID(ctx)`, `WithRequestID(ctx, id)` |
| **Header** | A label on the request that **travels over the network** | `X-Request-Id` (`HeaderRequestID`) |

---

## 2. The three nested functions: which runs when

```go
func requestID() connect.UnaryInterceptorFunc {            // LAYER 1
    return func(next connect.UnaryFunc) connect.UnaryFunc { // LAYER 2
        return func(ctx, req) (resp, error) {               // LAYER 3 ← the real logic
            ...
            return next(ctx, req)
        }
    }
}
```

**Real run** (scratchpad, connect v1.21.1, 2 procedures, 3 requests):

```
--- startup ---
LAYER 1 (outer)  ran: building the interceptor      ← once
LAYER 2 (middle) ran: wrapping a procedure          ← once per procedure (Create)
LAYER 2 (middle) ran: wrapping a procedure          ← once per procedure (Get)
--- 3 requests ---
LAYER 3 (inner)  ran: request for /svc/Create       ← EVERY request
LAYER 3 (inner)  ran: request for /svc/Get
LAYER 3 (inner)  ran: request for /svc/Get
```

Real-life example: **a security guard**.

| Layer | Building | When |
| --- | --- | --- |
| 1 | The agency **hires** a guard | Once, at startup |
| 2 | The guard is **posted at a door**. `next` = the room behind the door | Once per door, at startup |
| 3 | A **visitor arrives**: check the badge, then let them in with `next(...)` | **Every request** |

**Why split it?** At startup you know *which handler* (layer 2), but not *which request*.
The request only exists later (layer 3).

**Reading tip:** skip the wrapping and read only the innermost body. That's the only part
with logic; the rest is the same in every interceptor.

---

## 3. What the inner body does (lines 13–18)

```
id := header  OR  ctx          ← cmp.Or: first non-empty wins, so the header wins
if still empty → make new ID   ← NewRequestID()
put id on req's header         ← line 17
call next with id in ctx       ← line 18
```

Three situations, **one piece of code**:

| Situation | Header | ctx | Result |
| --- | --- | --- | --- |
| **Server side**: a request arrives from outside | ✅ has ID | empty | Read the header, put it in ctx (**fills ctx**) |
| **Client side**: this service calls another one | empty | ✅ has ID | Take it from ctx and write it to the outgoing header (**empties ctx into the header**) |
| **Nobody has one**: first service, or a background job | empty | empty | Make a new ID |

Client side detail: the outgoing request **already exists** (with empty headers); it just
hasn't been **sent** yet. That's why line 17 can write the header before it leaves.

### Line 17 on the way *in*: who reads the header after that?

**Nobody.** After line 17, the handler and everything after it use `RequestID(ctx)`. The only
header read is line 13, which runs *before* line 17. (Checked: the same holds for the rest of
episode 2's code, which also never writes the ID to the response.)

| Direction | Line 17 does | Needed? |
| --- | --- | --- |
| **Server side** (coming in) | Writes the ID onto the **incoming** request, often the same value already there | **No.** Harmless, and nobody reads it |
| **Client side** (going out) | Writes the ID onto the **outgoing** request before it's sent | **Yes, essential.** It's the only way the next service gets it |

**Why not skip it on the server side?** *(My inference, not from the video.)* One code path
instead of two. "Make sure the request has the ID, then continue" is correct in both directions,
it costs one map write, and a "client side only" branch would add a condition, a test and a
place for bugs while saving nothing you could measure. (Connect *can* tell which side you're
on, through the request's spec, so the branch is possible, just not worth it.)

Real-life example: a receptionist who **stamps every form** passing their desk, whether it's
arriving or leaving. On incoming forms the stamp isn't needed; on outgoing ones it's the whole point.
Stamping everything is simpler than deciding each time.

> Remember:
> 1. Writing to `req.Header()` on the server side does **not** send anything back to the caller.
>    It changes the incoming request, not the response.
> 2. When a line looks useless in one direction, ask whether it's needed in the *other*.
>    Shared client and server code is full of lines like this.

---

## 4. The full call flow

```
 BROWSER            GATEWAY                 IDENTITY                         BILLING
    │                  │                        │                               │
    │ Create org       │                        │                               │
    │ (no ID)          │                        │                               │
    │─────────────────▶│ no ID → make AAA       │                               │
    │                  │ header X-Request-Id:AAA│                               │
    │                  │───────────────────────▶│ SERVER interceptor:           │
    │                  │                        │  header AAA → ctx AAA         │
    │                  │                        │ handler runs (logs say AAA)   │
    │                  │                        │  ├ call billing #1            │
    │                  │                        │  │ CLIENT interceptor:        │
    │                  │                        │  │  ctx AAA → header AAA      │
    │                  │                        │  │───────────────────────────▶│ SERVER interceptor:
    │                  │                        │  │                            │  header AAA → ctx AAA
    │                  │                        │  │◀───────────────────────────│ (billing's ctx dies)
    │                  │                        │  └ call billing #2  → also AAA│
    │                  │                        │ handler returns               │
    │                  │◀───────────────────────│ (identity's ctx dies)         │
    │◀─────────────────│                        │                               │
    │                                                                           │
    │ View org  ───────▶ new action → NEW ID: BBB …                             │
```

### What crosses the network, and what doesn't

```
 PROCESS A                  network = BYTES ONLY                PROCESS B
 ┌─────────┐                                                   ┌──────────────────┐
 │ ctx (A) │ ── header X-Request-Id: AAA + body ─────────────▶ │ ctx (B) is BUILT │
 │         │                                                   │ from the header  │
 │         │ ◀── response: status + headers + body ─────────── │ dies at the end  │
 └─────────┘          (ctx never travels)                      └──────────────────┘
```

- **ctx never crosses the network.** Each process rebuilds its own from the header and
  throws it away when the request ends.
- The client gets the ID back **only if the server writes it into the response
  headers**. Line 17 writes to the *request*, so as written it doesn't echo it back.
  General practice: echo it, so support can ask a customer "what ID does your error
  show?" and find it in the logs.

---

## 5. When is the ID the same, and when is it new?

> **Same user action → same ID**, however many calls and services.
> **New action, or no action at all → new ID.**

| Case | Same or new? | Why |
| --- | --- | --- |
| identity calls billing **twice while handling** one "Create org" | **Same (AAA)** | Both calls use the same ctx. Logs for AAA must show *everything* that click caused |
| The user clicks again ("View org") | **New (BBB)** | A different action. Reusing AAA would mix two actions in the logs |
| A background job or nightly cleanup, after the request ended | **New** | It starts from `context.Background()`, which is empty, so line 15 makes one |

> ⚠ **Classic bug:** inside a handler, calling another service with `context.Background()`
> instead of `ctx`. The ID is lost, billing makes a new one, nothing fails, and the logs
> just stop connecting. **Inside a request, always pass the `ctx` you were given.**

### Grouping more than one request

| ID | Covers | Real-life example |
| --- | --- | --- |
| **Request ID** (this one) | One action across all services | One parcel's tracking number |
| **Session ID** | All of one user's actions while logged in | One shopping trip |
| **User / tenant ID** | Everything a user or customer did | The customer account |

Bigger systems use **distributed tracing** (for example OpenTelemetry and the W3C `traceparent`
header). It's the same idea, plus a sub-ID per hop to show how long each service took.
*(General practice, from memory, not course code.)*

---

## 6. Who creates the ID?

| Gateway is… | Who makes the ID |
| --- | --- |
| Our own Go service using this `rpc` package | **This same interceptor** (line 15), because nobody sent one |
| An off-the-shelf proxy (Nginx, Envoy, a cloud load balancer) | The proxy's own feature adds the header *(from memory, check its docs)*; our interceptor just reads it |

identity doesn't care which: "header present → use it; nothing → make one" covers both,
and also covers today, when you call identity directly from `api/identity.http`.

---

## 7. Interceptor vs. middleware

Same idea (wrap `next`, do something before and after), at a different level:

```go
func(next http.Handler) http.Handler               // HTTP middleware
func(next connect.UnaryFunc) connect.UnaryFunc     // Connect interceptor
```

| | HTTP middleware | Connect interceptor |
| --- | --- | --- |
| Sees | Raw HTTP: URL, headers, bytes | The decoded message, procedure name, Connect error codes |
| Runs for | Everything, `/healthz` included | Only the RPC calls it's attached to |
| Client side too? | No | **Yes**, for outgoing calls |

Real-life example: middleware is the **guard at the building's front gate**, who sees everyone.
An interceptor is the **receptionist inside one office**: they know which department you came for,
and they also handle calls going *out* of the office.

---

## 8. Unary vs. streaming (why it's called `UnaryInterceptorFunc`)

| Kind | Requests → responses | Real-life example |
| --- | --- | --- |
| **Unary** | 1 → 1 | One question at a counter. **All of episode 2** |
| Server streaming | 1 → many | Live cricket score updates |
| Client streaming | many → 1 | Handing in many forms, getting one receipt |
| Bidirectional | many ↔ many | A phone call |

You choose with the `stream` keyword in the `.proto`. The docs say `UnaryInterceptorFunc`
"only wraps unary RPCs. It has no effect on streaming RPCs." A full `connect.Interceptor`
also has `WrapStreamingClient` and `WrapStreamingHandler`. **If a streaming RPC is added later,
this interceptor silently skips it.** There's no error, just no request ID.

---

## 8b. Order matters: requestID → logging → recover (`rpc.go`)

```go
connect.WithHandlerOptions(
    connect.WithInterceptors(requestID(), logging(log)),  // line 11
    recovered(log),                                         // line 12
)
```

### It *is* an onion, like middleware

The docs (`go doc connect.WithInterceptors`) say: "Unary interceptors compose like an onion. **The first
interceptor provided is the outermost layer**: it acts first on the context and request,
and last on the response and error."

Real run (scratchpad, connect v1.21.1, 2026-12-24):
```
requestID: BEFORE next        ← outermost, goes first on the way in
  logging: BEFORE next
    HANDLER runs
  logging: AFTER next         ← on the way out, the order reverses
requestID: AFTER next         ← outermost, goes last on the way out
```

Every layer gets a **before** and an **after**. Logging uses both: it starts the timer on the way
in, and writes the log line on the way out.

### Why requestID must be *outside* logging

Logging reads `RequestID(ctx)` from **the ctx it was handed**. That ctx only has the ID if
requestID already ran on the way in. Swap them and every log line quietly says
`"request_id": ""`. *(Follows from the code; the log line itself wasn't printed in the run.)*

> Rule: a layer that **provides** something (an ID, a user, a deadline) sits **outside** the
> layers that **use** it.

### `recovered`: only when the handler panics, and its position matters

The docs say "WithRecover adds an interceptor that recovers from panics", so it's another
onion layer, placed by the order of the options. It does nothing unless the handler panics.

**As written (line 11, then 12): recover is innermost, nearest the handler.**
```
requestID: BEFORE
  logging: BEFORE
      HANDLER runs → panic("nil map write")
      recover: caught panic                       ← becomes a normal error right away
  logging: AFTER, sees err = internal: internal error   ✅ the failure is logged
requestID: AFTER, sees err = internal
CLIENT gets code: internal
```

**Lines 11 and 12 swapped: recover is outermost.**
```
requestID: BEFORE
  logging: BEFORE
      HANDLER runs → panic
recover: caught panic                             ← only at the outer edge
CLIENT gets code: internal
```
`logging: AFTER` **never runs**: a panic isn't a return value, so it flies straight through every
layer. There's **no "rpc failed" log line**, and the client still gets `internal`, so it looks fine
from outside. **Don't swap them.**

Real-life example: a dish breaks in the kitchen. With recover near the handler, the chef notes it
right there and the waiter (logging) records it in the shift log. With recover outermost, the
broken dish goes past the waiter, the customer still gets an apology, and the **shift log has no
record**.

### The whole stack

```
          request in                                   response out
              │                                             ▲
  ┌───────────▼─────────── requestID ──────────────────────┴───┐  gives ctx the ID
  │  ┌────────▼────────── logging ────────────────────────┴─┐  │  timer in; log line out
  │  │  ┌─────▼───────── recover ─────────────────────────┴┐ │  │  panic → `internal` error
  │  │  │           HANDLER (CreateOrganization)            │ │  │
  │  │  └───────────────────────────────────────────────────┘ │  │
  │  └────────────────────────────────────────────────────────┘  │
  └──────────────────────────────────────────────────────────────┘
```

**In one line:** one `rpc.HandlerOptions(log)` gives every service the same three guarantees,
in the right order: every call has an ID, every call is logged with it, and a panic becomes a
logged `internal` error instead of disappearing.

---

## 8c. The deadline interceptor (client side): why waiting forever chokes the gateway

### Waiting isn't free

Every call the gateway is waiting on **holds** a goroutine, memory, a slot on the connection
to identity, and the user's own connection. Normally it gives these back within milliseconds.
If identity **hangs**, nothing is given back, and new calls keep arriving.

**Calls held at once = calls arriving per second × how long each waits** (illustrative numbers):

| Situation | Arriving | Each waits | Calls held at once |
| --- | --- | --- | --- |
| Normal | 100/s | 0.02 s | **2** |
| Identity hangs, no deadline | 100/s | forever | 6,000 after a minute, **growing without limit** |
| Identity hangs, 2 s deadline | 100/s | ≤ 2 s | **about 200 at most**, then flat |

### Why it hurts everyone: cascading failure

The gateway is **shared** by every service. Full of calls stuck on identity, it has no room for
billing or monitor requests either. **One sick service takes down the whole front door.**

Real-life example: a call centre. Accounts never picks up, and there's no hold limit, so every
line fills with callers on hold for accounts, and callers for sales can't get through. With a
2-minute limit: "accounts isn't answering, try later", the line is freed and other teams stay reachable.

### What the deadline gives you: fail fast

```
no deadline:   gateway ──call──▶ identity (hung) ... waits ... waits ... gateway fills up 💥
with deadline: gateway ──call──▶ identity (hung) ... 2s ... ✋ "deadline_exceeded"
                                                 → resources freed, other routes keep working
```

- The user gets a quick, clear error instead of a spinner that never ends.
- The gateway stays healthy for every other route.
- `classify()` treats `deadline_exceeded` as **our side failed**, so it's logged as a real problem.

### Why on the *caller* (client), not on identity's server?

1. **Only the caller knows how long it can wait.** A user-facing gateway might allow 2 s; a
   nightly batch job might allow 30 s. The server can't know who's waiting.
2. **A hung server can't rescue you.** If identity is frozen, unreachable, or the network has silently
   dropped, any timer *inside identity* may never fire, or its answer never arrives. **Only
   the caller's own clock is guaranteed to run.** Protecting yourself is your job.

### Two details

- **A deadline only ever gets shorter.** If the caller already has 0.5 s left, a 2 s timeout
  doesn't extend it: `context.WithTimeout` keeps the earlier deadline (documented in `context`).
- **The deadline travels.** Connect sends the remaining time to the server in a header, so the
  server can also stop work nobody is waiting for. *(From memory; check the Connect deadline docs.)*

**In one line:** waiting forever turns one slow service into a full gateway; a deadline on the
caller caps the wait, so a failure stays in one place instead of spreading.

---

## 9. Quick self-check

1. Lines 10–11 run how often? Line 12?
2. Why does line 13 check `ctx` *as well as* the header?
3. Does ctx come back to the caller with the response? What does?
4. identity calls billing twice in one handler. Same ID or different?
5. A nightly job calls billing. Where does its ID come from?
6. You add a streaming RPC. What happens to its request ID?
7. On an incoming call, who reads the header line 17 just set? Then why keep the line?
8. Swap `requestID()` and `logging(log)`. What goes wrong, and does anything fail loudly?
9. Swap lines 11 and 12 in `rpc.go`, then make the handler panic. Which log line disappears?
10. Identity hangs and there's no client deadline. Why does *billing* start failing at the gateway?
11. Why does the deadline belong on the caller, not on identity's server? (Two reasons.)
12. *(Open, your answer is pending)* A client sends a 10,000-character `X-Request-Id`. Trust it as it is?
