# `buf.yaml`: lint, breaking, and when each one runs

> Mentor note: `buf.yaml` is about 10 lines, but it encodes two hard-won lessons from
> every team that has shared an API: **contracts drift into a mess** and **contracts get
> changed under people's feet**. Lint fixes the first. Breaking-change detection fixes the
> second.

Facts were checked against the official Buf docs (Dec 2026):
https://buf.build/docs/configuration/v2/buf-yaml/,
https://buf.build/docs/lint/rules/, https://buf.build/docs/breaking/rules/.
Written before buf was installed. Later confirmed by running buf 1.76.0: rule IDs are
case-sensitive (see [buf-gen-yaml.md](buf-gen-yaml.md) Q6). See that file for buf.gen.yaml and all buf Q&A.

---

## 1. First principles: why a contract needs guards

From [connectrpc.md](connectrpc.md): the `.proto` file is **the contract** between
services. Code in other services, other teams or even other languages is generated from it.

Once other people depend on something, two things go wrong over time:

| Risk | Real-life example | Guard |
| --- | --- | --- |
| **It becomes inconsistent and messy.** Every developer names things their own way | A city where every builder picks their own socket shape and wire colours | **Lint**: the building code |
| **Someone changes it and silently breaks the people who depend on it** | The post office renumbers every house on your street. Letters already in the post go to the wrong door | **Breaking**: the inspector who compares the new plan with the old one |

Neither is about whether your code *works today*. Both are about whether it keeps working
**as the team, the services and time grow**.

---

## 2. Your file, line by line

```yaml
version: v2           # config format version (v2 is current; v1/v1beta1 are older)
modules:
  - path: proto       # where the .proto files live, relative to this buf.yaml
breaking:
  use:
    - FILE            # which breaking-change rule set to enforce
lint:
  use:
    - STANDARD        # which style rule set to enforce
```

- **`version: v2`**: tells buf how to read the file. The docs accept only `v2`, `v1` or `v1beta1`.
- **`modules[].path: proto`**: "my contracts live in `proto/`". This is why your file sits at
  `proto/pulse/identity/v1/organizations.proto`: everything under `proto/` is the module, and
  the folders below it (`pulse/identity/v1`) become the **package path**.
- **`breaking.use` / `lint.use`**: which rule sets to apply. Interesting fact: both values you
  chose are the **defaults**. If you deleted those sections, buf would still use `STANDARD`
  and `FILE`. My inference (not from the video): the author writes them out anyway so the
  choice is **visible and deliberate**, not hidden in a default. That's a good habit.

> ⚠ Rule IDs are **case-sensitive**. `File` fails with
> `"File" is not a known rule or category ID`. Use `FILE`.

---

## 3. Lint (`STANDARD`): the building code

### What it is

`buf lint` reads your `.proto` files and checks them against style rules. It doesn't
care whether the code runs. It cares whether the contract is **consistent and future-proof**.

The levels, from loosest to strictest: `MINIMAL` < `BASIC` < `STANDARD`. Passing
`STANDARD` means you also pass the other two.

### What `STANDARD` enforces, and *why* each rule exists

| Rule (as named in the docs) | What it demands | Why it matters (the real lesson) |
| --- | --- | --- |
| `PACKAGE_VERSION_SUFFIX` | The package ends in a version, such as `pulse.identity.v1` | You will one day need an incompatible change. With `v1` in the name, you can add `v2` **next to it** and let old clients keep using `v1`. It's like a new edition of a textbook: the old edition stays on the shelf |
| `DIRECTORY_SAME_PACKAGE` (and related) | Files in a folder share one package, and the folder path matches the package | Anyone can find a type from its name alone. `pulse.identity.v1` lives in `pulse/identity/v1/`, like a library where the shelf number matches the catalogue |
| `ENUM_ZERO_VALUE_SUFFIX` | An enum's `0` value ends in `_UNSPECIFIED` | In proto3, a field that was **never set reads as 0**. If `0` meant `ACTIVE`, a client that forgot to set the status would silently create an *active* account. It's like a paper form with "Yes" pre-ticked. `_UNSPECIFIED` makes "forgot to fill in" visible |
| `FIELD_LOWER_SNAKE_CASE` | Field names look like `org_id`, not `OrgId` | One naming style, so every language's code generator maps names predictably (Go gets `OrgId`, JSON gets `orgId`) |
| `SERVICE_SUFFIX` | Services end in `Service` | It's a convention, so you can tell at a glance what a name is |
| `RPC_REQUEST_STANDARD_NAME`, `RPC_RESPONSE_STANDARD_NAME`, `RPC_REQUEST_RESPONSE_UNIQUE` | `GetUser` takes `GetUserRequest` and returns `GetUserResponse`, used by that RPC only | If two RPCs share one request message, adding a field for one **silently changes the other**. A dedicated message per RPC means each one can change on its own. It's like giving each department its own form instead of one shared form that everyone keeps scribbling on |

> Mentor note: most lint rules look pedantic on day 1. Every one of them is a scar from
> a production incident somewhere. When a rule annoys you, ask "what went wrong for
> someone that made them write this rule?". That question teaches you API design.

---

## 4. Breaking (`FILE`): the inspector who compares old and new

### First principle: what actually travels over the wire

Protobuf binary does **not** send field names. It sends **field numbers**:

```proto
message User { string name = 2; }   // on the wire: "field #2 = 'Asha'"
```

The real-life version is a **numbered paper form**. The office doesn't read the labels; it
reads "box 2". So:

| Change | Binary wire | Generated Go code | JSON (Connect can speak JSON!) |
| --- | --- | --- | --- |
| Rename `name` → `full_name` (same number) | ✅ fine, box 2 is still box 2 | ❌ `.Name` no longer exists, compile errors | ❌ JSON uses names, so old clients send `name` and it's lost |
| Change number `2` → `3` | ❌ old clients write box 2, new servers read box 3 | ✅ compiles | ✅ fine |
| Change type `string` → `int32` | ❌ garbage or decode errors | ❌ | ❌ |
| Delete a field, later reuse its number for something else | ❌ old data gets read as the new field, **silently** | – | – |
| **Add** a new field with a new number | ✅ old clients ignore it | ✅ | ✅ |

**Adding is safe. Renaming, renumbering, retyping and removing are not.**
`buf breaking` catches the unsafe ones **before** they ship, instead of after a client breaks.

### The categories: how strict is the inspector?

From strictest to most lenient (passing a stricter one implies passing every looser one):

| Category | Protects | When teams choose it |
| --- | --- | --- |
| **`FILE`** (yours, and the default) | Generated source code, **per file**. Moving a message to another file counts as breaking | You want the strongest guarantee. The docs say it's needed for C++/Python and safest for "all generated languages" |
| `PACKAGE` | Generated source code, **per package**. Moving between files in a package is OK | The docs mention it suits languages like Go |
| `WIRE_JSON` | Binary **and JSON** encoding | The docs call it "the recommended minimum". Use it if you use Connect or gRPC JSON. Note the renaming row above: Connect + JSON means names matter |
| `WIRE` | Binary encoding only | Only if nobody ever uses JSON |

> Mentor note: `FILE` is the "strict by default, loosen later if you have a reason" choice.
> Loosening is easy; tightening after people have built on loose rules is painful.

### What does it compare against?

`buf breaking` needs **two versions**: what you have now and what's already "out there".
The docs show:

```bash
buf breaking --against '.git#branch=main'
```

That means "compare my working copy with the `.proto` files on `main`". The docs say the
"against" side can also be a tag, a tarball, a Buf image or a module on the Buf Schema Registry.

### And when you *must* make a breaking change?

You don't edit `v1`. You create `pulse/identity/v2`, run both side by side, move clients
over, and later retire `v1`. That's exactly why lint insisted on the `v1` suffix: the two
rules work as a pair.

---

## 5. When does all of this run?

The most important point: **`buf.yaml` is development-time tooling only.** Nothing in
production reads it, and your running service never runs lint or breaking. They guard the
**contract before code is generated and merged**.

| Moment | What runs | Why there |
| --- | --- | --- |
| While editing `.proto` | `buf lint` (by hand, or an editor plugin) | The fastest feedback: fix names while they're fresh |
| Before generating code | `buf lint` then `buf generate` | Don't generate code from a contract that breaks the rules. **Episode 2 wires exactly this pair into one make target** |
| Before merge (CI on a pull request) | `buf lint` **and** `buf breaking --against <main>` | This is the gate that matters: nobody merges a contract change that breaks existing callers. The docs recommend running it locally and in CI (there's an official GitHub Action) |
| In production | **nothing from buf** | Only the generated Go code runs, and it doesn't know `buf.yaml` exists |

`buf generate` and `buf lint`/`buf breaking` are **separate commands**. The docs I read don't
say that generate runs lint automatically, so if you want lint to run, call it yourself
(that's why the make target calls both).

### Why doesn't episode 2 run `buf breaking`?

My inference, not from the video: there's **nothing to compare against yet**. `v1` is
brand new, no client depends on it, and there's no `main` history of the proto. Breaking
checks start to matter once a contract has **real consumers**: in a real project, from
the first release or the first merge to `main`. Watch for whether the course adds it to
CI later.

---

## 6. Quick recap (say it out loud)

- **Lint** = is the contract *well-formed and consistent*? → the building code.
- **Breaking** = did I change the contract in a way that *hurts existing callers*? → the
  inspector comparing old and new plans.
- **Adding fields is safe; renaming, renumbering, retyping and removing are not.**
- Both run on **developer machines and in CI**, never in production.

## 7. Questions to answer yourself (be ready to defend these)

1. Your service is the only caller of its own API today. Why turn on breaking checks at all?
2. Connect can speak JSON. Why does that make `WIRE` the wrong choice for this project?
3. You must remove a field. What do you do so its number is never reused?
   (Hint: look up the `reserved` keyword in the protobuf language guide.)
4. Why does `ENUM_ZERO_VALUE_SUFFIX` matter *more* in proto3 than it would in a language
   where fields can be null?
