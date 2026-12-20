# `buf.gen.yaml`, plus every buf question so far

> Mentor note: `buf.yaml` says **what the contract must look like** (lint, breaking).
> `buf.gen.yaml` says **what code to produce from it**. One is the building code, the other
> is the factory's production line. Keep the two jobs separate in your head.

**Evidence:** sections 1–3 were checked by actually running `buf generate` (buf 1.76.0,
`protoc-gen-go` v1.36.12, `protoc-gen-connect-go` v1.21.1) on a scratch copy of this
repo's proto and buf files, on 2026-12-19. Where something came from the docs or from
memory instead, it says so.

---

## 1. First principles: why generate code at all?

A `.proto` file is language-neutral. Go can't import it. Something has to **translate the
contract into Go types and functions**.

Real-life example: an architect's **blueprint** (the `.proto`) is not a house. A factory
reads it and **prefabricates the parts**: walls (message structs) and doors and wiring
(client and server code). You don't hand-carve the walls. If the blueprint changes,
you re-run the factory.

The translation is done by **plugins**: one plugin per kind of output. `buf generate` is
the foreman. It reads the `.proto` files, hands them to each plugin and writes out what
the plugins return.

```
proto/…/organizations.proto
        │  buf generate (reads buf.gen.yaml)
        ├── protoc-gen-go          →  gen/pulse/identity/v1/organizations.pb.go               (messages)
        └── protoc-gen-connect-go  →  gen/pulse/identity/v1/identityv1connect/organizations.connect.go  (client + handler)
```

That's the real tree the scratch run produced.

---

## 2. Your file, line by line

```yaml
version: v2                                   # config format, same idea as buf.yaml
clean: true                                   # wipe the output folder before generating
managed:
  enabled: true                               # buf sets Go-specific options for you…
  override:
    - file_option: go_package_prefix          # …using this rule for the Go import path
      value: github.com/luckyparakh/pulse/gen #    = <your go.mod module>/gen
plugins:
  - local: protoc-gen-go                      # plugin 1: message structs (.pb.go)
    out: gen
    opt: paths=source_relative
  - local: protoc-gen-connect-go              # plugin 2: Connect client + handler (.connect.go)
    out: gen
    opt:
      - paths=source_relative
      - simple                                # plain Go signatures (see 2.5)
```

Your file is identical to the author's except for the `value`, which correctly uses **your**
module path (`go.mod` → `module github.com/luckyparakh/pulse`). If you had copied the
author's path, the generated imports would point at their repo, not yours.

### 2.1 `clean: true`: start from an empty folder

The docs say `clean` "deletes the directories … specified in the `out` field for all plugins
before running code generation".

**Tested:** a hand-written `gen/notes.txt` was **deleted** by the next `buf generate`.

- **Why:** when you rename or delete an RPC or a `.proto` file, the old generated file would
  otherwise stay behind and still compile. That's like a factory that never clears its old
  stock: you ship a part that's no longer in the blueprint.
- **The rule it implies:** **never put hand-written code in `gen/`.** It will be wiped.

### 2.2 `managed` + `go_package_prefix`: keep Go details out of the contract

Without managed mode, every `.proto` would need a Go-only line such as
`option go_package = "github.com/…/gen/pulse/identity/v1;identityv1";`. The contract is meant
to be language-neutral, so Go details don't belong in it. Imagine a Java team sharing the file.

The docs say managed mode "moves those options out of `.proto` files and into
`buf.gen.yaml`."

**What buf computed (observed in the scratch run):**

| Proto package | Go import path | Go package name |
| --- | --- | --- |
| `pulse.identity.v1` | `github.com/luckyparakh/pulse/gen/pulse/identity/v1` | `identityv1` |

The import path is the prefix plus the proto's folder. The package name `identityv1` is the
last two parts of the proto package, joined. That's what the run produced; the docs I read
don't spell out the naming rule.

### 2.3 `local:` plugins: binaries on **your** PATH

`local: protoc-gen-go` means "run the program called `protoc-gen-go` from my PATH". The docs
say it points "to a protoc plugin binary on your `${PATH}`". The other option is `remote:`, where the
plugin runs on Buf's servers (the BSR).

- **Why local:** no network or account needed, and the version is whatever you installed. That
  last part is also the trap (see section 4, Q5): **your installed version must match the library
  version in `go.mod`.**
- `out: gen` is where that plugin's files go. `opt:` passes options to the plugin.

### 2.4 `paths=source_relative`: mirror the proto folder layout

**Observed:** `proto/pulse/identity/v1/organizations.proto` became
`gen/pulse/identity/v1/organizations.pb.go`, the same folders under `gen/` as under `proto/`.

Without it, protoc-gen-go's default (`paths=import`) builds the folders from the full
Go import path, so you'd get something like `gen/github.com/luckyparakh/pulse/gen/pulse/…`.
That comes from memory of protoc-gen-go's docs and wasn't tested here. The authoritative
page is https://protobuf.dev/reference/go/go-generated/#package

### 2.5 `simple`: plain Go function signatures

**Tested both ways** with your own proto (the option exists in v1.21.1's
`cmd/protoc-gen-connect-go/main.go`):

```go
// WITH simple (your file):
CreateOrganization(context.Context, *v1.CreateOrganizationRequest) (*v1.CreateOrganizationResponse, error)

// WITHOUT simple:
CreateOrganization(context.Context, *connect.Request[v1.CreateOrganizationRequest]) (*connect.Response[v1.CreateOrganizationResponse], error)
```

- **What you gain:** handlers look like normal Go functions, which are easier to read and easier to
  call in tests. There's no `connect.NewRequest(...)` / `resp.Msg` wrapping.
- **What you give up:** the wrappers are where request and response **headers** live. In
  simple mode they aren't in the signature, so you reach them another way. That wasn't
  checked here; look it up in the Connect docs when you first need a header.
- My inference (not from the video): the author chose readability, because episode 2 doesn't
  need headers in the handlers. Watch whether that changes later.

> Note: the illustrative call in [connectrpc.md](connectrpc.md) section 3 uses
> `connect.NewRequest`, which is the **non-simple** style. With your config the client call
> takes the plain `*Request` struct.

---

## 3. When does generation run, and who runs it?

| Moment | What | Why |
| --- | --- | --- |
| After every `.proto` change | `buf lint` then `buf generate` (episode 2 puts both in one make target) | Generated code must always match the contract |
| Commit | Course style: the generated `gen/` folder is committed along with the `.proto` | My inference: anyone can `go build` without installing buf and plugins. Some teams generate in CI instead; both are valid |
| CI (real projects) | Regenerate, then fail if `git diff` shows changes | Catches "changed the proto, forgot to regenerate" |
| Production | Nothing; only the compiled generated code runs | buf is a development tool |

The rule from CLAUDE.md applies: **generated code is generated, not typed.** Run the
author's command and never edit files in `gen/` by hand (`clean: true` would wipe the edits
anyway).

---

## 4. Every buf question asked so far (Q&A)

**Q1. How do I install buf?**
Go is already installed, so: `go install github.com/bufbuild/buf/cmd/buf@latest`. It lands
in `C:\Users\rishi.parakh\go\bin` (already on PATH). The course doesn't pin a buf version.
Other ways (npm, release binaries): https://buf.build/docs/installation
*Status 2026-12-19: installed, buf 1.76.0.*

**Q2. Is buf alone enough?**
No. `buf.gen.yaml` uses two **local** plugins, so they must be on PATH too. Pin them to
the course versions (`author/ep02:go.mod`):
```powershell
go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12
go install connectrpc.com/connect/cmd/protoc-gen-connect-go@v1.21.1
```
Check in a **new** terminal: `protoc-gen-go --version`, `protoc-gen-connect-go --version`.

**Q3. How do I use the author's Go version only in this project?**
The `go` line in `go.mod` is the switch. With `GOTOOLCHAIN=auto` (the default), running
`go get go@1.27.1` in the repo makes every `go` command **inside this folder** use 1.27.1.
Outside it you still get your installed go1.26.0. Check with `go version` inside and outside
the repo.

**Q4. Where does that Go toolchain get downloaded?**
It's stored as a module in the module cache:
`C:\Users\rishi.parakh\go\pkg\mod\golang.org\toolchain@v0.0.1-go1.27.1.windows-amd64\`
(the zip is under `…\pkg\mod\cache\download\golang.org\toolchain\@v\`). It takes about 250 MB, and
`Program Files` and PATH aren't touched. Only `go.mod` changes in the repo. Remove it with
`go clean -modcache` (careful: that clears the **whole** cache).

**Q5. Why pin the plugins but not buf?**
The plugins **write code that imports** libraries from your `go.mod`. If the plugin
version and the library version don't match, the generated code may not compile. buf only
reads files and runs plugins.
*Status 2026-12-19: the installed `protoc-gen-go` was **v1.36.10** (from an older project) and
`protoc-gen-connect-go` was **missing**. Re-run Q2.*

**Q6. `buf lint` says `"File" is not a known rule or category ID`. Why?**
Rule and category IDs are **case-sensitive**: `FILE`, not `File`. buf validates the
**whole** `buf.yaml` before running any command, which is why a typo in the `breaking`
section stops `lint`. Config files should fail early and loudly.

**Q7. Does `buf generate` run lint for me?**
Not according to the docs I read; they're separate commands. That's why episode 2's
make target runs `buf lint` first, then `buf generate`.

**Q8. What's the difference between `buf.yaml` and `buf.gen.yaml`?**
`buf.yaml`: where the protos are and what rules they must follow (lint, breaking).
`buf.gen.yaml`: which plugins turn them into code, and where the output goes.
See [buf-yaml.md](buf-yaml.md).

---

## 5. Questions to answer yourself (be ready to defend these)

1. Why not write `option go_package` in the `.proto` and skip managed mode? Who pays the
   cost if you do?
2. `clean: true` deletes `gen/`. What goes wrong *without* it after you rename an RPC?
3. What would you lose if you dropped `simple`, and what would you gain?
4. Should `gen/` be committed or generated in CI? Give one argument for each.
