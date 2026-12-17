# Why `run-%` builds and then `exec`s, instead of `go run`

The Makefile target:

```make
run-%:
	go build -o bin/$* ./cmd/$*
	exec bin/$*
```

`make run-monitor` builds `./cmd/monitor` into `bin/monitor`, then runs it.

## Who is running

Make runs each recipe line in its own shell.

**`go run ./cmd/monitor`:**
```
make
 └─ sh
     └─ go           (the go tool: compiles, then starts your program)
         └─ monitor  (built into a temp folder)
```

**`go build` then `exec bin/monitor`:**
```
make
 └─ monitor          (the shell replaced itself with monitor)
```

`exec` tells the shell: don't start a child, **replace yourself** with this program
(same process ID). No shell is left in between.

## What happens on Ctrl+C

Ctrl+C sends an interrupt signal (SIGINT). The goal: the service gets it, shuts down
cleanly and exits with status 0.

- **`go run`:** the go tool sits in the middle and exits with its own status, not your
  program's. `go help run` says: "The exit status of Run is not the exit status of the
  compiled binary." Make sees non-zero and prints
  `make: *** [Makefile:16: run-monitor] Error 1`, even though the service stopped fine.
- **`exec`:** Make's child *is* the service. The signal goes straight to it and its exit
  status goes straight back to Make. Clean shutdown, exit 0, no error. A clean stop.

## Other reasons to build first (my reading, not the author's)

- **One real binary.** `bin/monitor` can be run again, inspected or deployed, like the
  production artifact. `go run` builds a throwaway binary each time.
- **Clearer failures.** If compilation fails, the `go build` line fails and Make stops
  before anything starts.

## Why `run-%` isn't in `.PHONY`

`run-%` is a pattern rule (`$*` is what `%` matched). `.PHONY` doesn't take patterns:

- `.PHONY: run-%` declares a target literally named `run-%`, so it has no effect.
- `.PHONY: run-monitor` **breaks** it: Make skips pattern-rule lookup for phony
  targets and prints `Nothing to be done for 'run-monitor'`.

It's safe without `.PHONY` because nothing creates a file named `run-monitor`.
(Verified with GNU Make 4.4.1.)

## Caveats

- The Ctrl+C behaviour wasn't tested: it is how Unix shells, Make and Go handle
  signals. Windows delivers Ctrl+C differently; use WSL if shutdown looks odd.
- Shells like `bash` often do this `exec` on their own for a single command. Writing
  `exec` makes it explicit and guaranteed.

## One line

`exec` lets the service take the shell's place, so Ctrl+C goes straight to it and its
clean exit status goes straight back to Make.
