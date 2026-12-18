# Learn
- server_test.go
  - Passing up and down func, having same sign as Check with gives fake output
  - Cancel() context just after Server was run to check clean shutdown
  - "localhost:0" means connect to any free port; :0 means "any free port". Port 0 is a special value: it tells the operating system, "pick any free port for me."
  - `httptest`: calling the server without a network
    - `httptest.NewRequest(http.MethodGet, tt.path, nil)` builds an `*http.Request`, the
      same type handlers receive from a real client. `nil` means no body. Like writing a
      letter without posting it.
    - `httptest.NewRecorder()` creates a fake `http.ResponseWriter` that **records**
      everything the handler writes instead of sending it over the network:
      - `rec.Code`: the status code set by `WriteHeader` (200 or 503)
      - `rec.Body`: the bytes written (the JSON)
      - `rec.Header()`: the headers (`Content-Type`)
    - `srv.ServeHTTP(rec, req)` calls the server **directly**, as a normal function
      call. It works because `Server` has a `ServeHTTP` method, so it satisfies
      `http.Handler` (the "Satisfy httpHandler interface" comment in `server.go`). A
      real `http.Server` does the same for every request that arrives; the test just
      skips the network.

      ```text
      Real life:   client ──network──▶ http.Server ──▶ srv.ServeHTTP(realWriter, req)
      In the test:                                    srv.ServeHTTP(recorder,   fakeReq)
      ```
# Break

## Postgres down while the service runs

- What I broke:   `docker compose stop postgres` while identity was running
- Prediction:     healthz should run fine but readz should fail
- Actual:         /healthz → 200   /readyz → 503 <'postgres': 'down'>
- Log line:       "error"-"failed to connect to `user=pulse database=identity`:\n\t[::1]:5432 (localhost): dial error: dial tcp [::1]:5432: connectex: No connection could be made because the target machine actively refused it.\n\t127.0.0.1:5432 (localhost): dial error: dial tcp 127.0.0.1:5432: connectex: No connection could be made because the target machine actively refused it.\n\t[::1]:5432 (localhost): dial error: dial tcp [::1]:5432: connectex: No connection could be made because the target machine actively refused it.\n\t127.0.0.1:5432 (localhost): dial error: dial tcp 127.0.0.1:5432: connectex: No connection could be made because the target machine actively refused it."
- Why:            healthz = "is the process alive?", readyz = "can it do its job?"
- Restart:        after `docker compose start postgres`, readyz → 200

## Ctrl+c is interupt
- What I broke:   ctrl+c to stop the server
- Prediction:     should stop cleanly and with proper logs
- Actual:         logs printed, was clean shutdown
- Log line:       {"time":"2026-12-18T06:59:10.751Z","level":"INFO","source":{"function":"server.(*Server).Run","file":"server.go","line":107},"msg":"shuting down","service":"identity","grace":"10s"}
  
{"time":"2026-12-18T06:59:10.751Z","level":"INFO","source":{"function":"server.(*Server).Run","file":"server.go","line":114},"msg":"stopped","service":"identity"}
- Why:            because we added a context on this interupt, which sends signal to Shutdown the server
- Restart:        start service again