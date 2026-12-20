# Request ID: quick Q&A

File: `internal/platform/rpc/requestid.go`

**Q: What is a request ID for?**
A: It's one label that follows a request through every service, so you can search all the
logs for that label and see the request's whole journey.

**Q: Why is the key an empty struct (`requestIDKey struct{}`) and not a string like `"id"`?**
A: Every package a request passes through puts values in the same context. If two packages
both use the string `"id"`, one silently overwrites the other. We saw it happen: the
request ID was replaced by a user ID, with no error. A private type can't clash: no other
package can even write `requestIDKey{}`, so nobody else can make the same key.
The Go docs say it too: keys "should not be of type string or any other built-in type".

**Q: Why `struct{}` and not `type requestIDKey string`?**
A: Both are safe. `struct{}` takes 0 bytes and costs nothing to store, so it's the usual choice.

**Q: What does the key look like?**
A: An empty value whose *type* is its identity: `requestIDKey{}`. All of them are equal,
so the "put" function and the "get" function find each other. Printed, the context looks like:
`context.Background.WithValue(rpc.requestIDKey, REQ-123)`

**Q: Why the two small functions `WithRequestID` and `RequestID`?**
A: The key is private, so these are the only way in or out. Nobody can read or write the
value by mistake.

**Q: The header already has the ID. Why also put it in the context?**
A: The header only exists at the door. Inside the service, your handler and store receive
`ctx` and the message, never the headers (look at their signatures). So:
1. **Deep code can't see headers.** `ctx` is the only thing that reaches the store and the logs.
2. **Passing headers everywhere would tie the store to HTTP** and change every function's parameters.
3. **Sometimes there's no header.** The server makes a new ID, and it has to be kept somewhere.
4. **Calling the next service means a new, empty request.** The ID is copied from `ctx` into its header.

**Q: Where is `HeaderRequestID` (`X-Request-Id`) used?**
A: Only at the edges:
- **Request comes in:** read the header (or make a new ID) → put it in `ctx`.
- **Calling another service:** take it from `ctx` → write it into the outgoing header.

Everything in between uses `RequestID(ctx)`.

**Q: A simple picture?**
A: A hospital. The **header** is the referral letter, read once at reception. The **context** is
the wristband that every department scans. Sent to another hospital? They get a new letter,
copied from your wristband.

```
header (between services)  →  ctx (inside one service)  →  header (next service)
```

**Open question for you:** a client sends an `X-Request-Id` 10,000 characters long. Should you trust it as it is?
