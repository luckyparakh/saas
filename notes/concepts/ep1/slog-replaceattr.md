# slog `ReplaceAttr`, from first principles

Context: `internal/platform/logs/logs.go`

```go
func New(w io.Writer, service string, level slog.Level) *slog.Logger {
	h := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level, ReplaceAttr: utc})
	return slog.New(h).With("service", service)
}
```

- `w io.Writer` is passed in so tests can pass a `bytes.Buffer` and read the logs back.
  Production passes `os.Stdout`. (Same idea as `getEnv` in `config.Load`.)
- `ReplaceAttr: utc` is explained below.

All outputs below are real, from small programs run with Go 1.26.0.

## 1. What a log line is made of

```go
logger.Info("user login", "user", "asha", "attempt", 2)
```

slog builds a **record**:
- three built-in pieces: `time`, `level`, `msg`;
- my own fields: `user`, `attempt`.

Each piece is a **field**, called an `Attr` (attribute). An `Attr` is a struct with two
parts:

```go
type Attr struct {
	Key   string // "user"
	Value Value  // "asha"
}
```

This log line has 5 Attrs.

## 2. Who turns it into text

The **handler** (`slog.NewJSONHandler`) writes the record as JSON, **one field at a
time, in order**.

## 3. What `ReplaceAttr` is

A checkpoint the handler passes through **for each field, just before writing it**:
"I'm about to write this one field. Give me back what to write instead."

```go
ReplaceAttr func(groups []string, a slog.Attr) slog.Attr
```

**It does not get all fields at once.** It is called once per field:

```
call 1: groups=[]  key="time"     value=2026-12-13 20:49:01.6787606 +0530 IST
call 2: groups=[]  key="level"    value=INFO
call 3: groups=[]  key="msg"      value=user login
call 4: groups=[]  key="user"     value=asha
call 5: groups=[]  key="attempt"  value=2
{"time":"2026-12-13T20:49:01.6787606+05:30","level":"INFO","msg":"user login","user":"asha","attempt":2}
```

5 fields, 5 calls, one field each.

**Analogy:** an inspector next to a conveyor belt. Items pass one at a time; for each one
the inspector lets it through, swaps it for a modified version, or takes it off.

## 4. Why return `a`

**Whatever the function returns is what gets written.** The handler uses only the return
value.

| Return | Result |
| --- | --- |
| `return a` | field written unchanged |
| change it, then `return a` (e.g. `a.Key = "message"`) | changed field written |
| `return slog.Attr{}` | field dropped |

`a` is a copy (struct passed by value, not a pointer), so changing it does nothing unless
I return it.

If every field returns empty, everything is dropped, including `time`, `level` and
`msg`:

```
{}
```

So the function must end with `return a`: "everything I didn't touch goes through
unchanged."

## 5. What a group is

A **group** puts several fields under one name, which becomes a nested JSON object:

```go
logger.Info("request done",
	slog.Group("http", "method", "GET", "status", 200),
	"user", "asha")
```

```
{"time":"...","level":"INFO","msg":"request done","http":{"method":"GET","status":200},"user":"asha"}
```

What `ReplaceAttr` received:

```
call 4: groups=["http"]  key="method"  value=GET
call 5: groups=["http"]  key="status"  value=200
call 6: groups=[]        key="user"    value=asha
```

- **`groups` says where the field lives:** `["http"]` means inside `http`; `[]` means
  top level.
- **The group itself is never passed in,** only its contents. Go docs: "ReplaceAttr is
  never called for Group attributes, only their contents."
- **Why it's useful:** a top-level `status` and an `http.status` can be told apart.
- **In my code:** no groups, so `groups` is always empty. Ignore it, but it stays in
  the signature.

## 6. Example: rename, hide, drop

```go
ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
	switch a.Key {
	case slog.MessageKey: // rename the built-in "msg" key
		a.Key = "message"
	case "password": // hide a secret
		a.Value = slog.StringValue("[REDACTED]")
	case slog.TimeKey: // drop the time field
		return slog.Attr{}
	}
	return a
},
```

Without it, then with it:

```
{"time":"2026-12-13T20:22:35.0438425+05:30","level":"INFO","msg":"user login","user":"asha","password":"hunter2"}
{"level":"INFO","message":"user login","user":"asha","password":"[REDACTED]"}
```

## 7. The whole flow

```
logger.Info(...)
   → record: time, level, msg, my fields
   → handler, for each field in turn:
        result := ReplaceAttr(groups, field)
        if result is empty → skip it
        else               → write result
   → one JSON line
```

## Tips

- Compare with `slog.TimeKey`, `slog.LevelKey`, `slog.MessageKey`, not the strings
  `"time"`, `"level"`, `"msg"`.
- Always end with `return a`, or every other field disappears.
- It runs on every field of every log line: keep it fast.
- Common uses (from the Go docs): rename built-in keys, convert types, hide personal
  information, remove fields.

## One line

`ReplaceAttr` gets one field and returns one field: unchanged, changed, or empty to drop
it.
