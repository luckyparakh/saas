# Go Microservices Course: Study Plan

Dec 11, 2026 · @Rishi Parakh

Follow the author and type every line, with five checks in each episode that show whether it is sticking: predict, test, break, rebuild, note. The plan covers episodes 1–19 of [Go Microservices: Build a SaaS Backend From Scratch](https://www.youtube.com/watch?v=OgVhHfQsA-Q), whose code is at [dev-marker/pulse](https://github.com/dev-marker/pulse).

## Setup

Do this once, before episode 1.

- **Tools:** Go 1.27 or newer, Docker and `make`, as the repository's README requires.
- **VS Code:** the Go and REST Client extensions. Turn AI code completion off in this folder, or the code is not being typed.
- **Notebook:** paper, beside the keyboard, so nothing pulls you out of the video.
- **Repository:** your own, started from an empty folder as the course does. The author's code is added as a remote for comparison only.

```bash
mkdir pulse && cd pulse && git init
git remote add author https://github.com/dev-marker/pulse.git
git fetch author
mkdir notes
```

## Each episode

An episode is about one hour of video and takes about three hours of work, split over two sittings. The three-hour figure is an estimate; time episode 1 and correct it.

| Step | What you do | Time | Where |
| --- | --- | --- | --- |
| 1. Recall | Write the last episode's three decisions from memory, then check them | 5 min | Notebook |
| 2. Primer | Only when a new tool appears (episodes 2, 3, 8, 13, 18): read that tool's official concepts page | 15 min | Browser |
| 3. Type along | Type every line yourself. Before the author solves each chapter's problem, pause and write how you would solve it and what could fail. Mark any line you cannot explain with `// ?`. Run the tests and commit at the end of each chapter | About 2 hours | VS Code, notebook |
| 4. Break | Break one thing, predict the result, then run it. Also repeat every failure the author stages | 5 min | VS Code |
| 5. Rebuild | Delete the piece the episode is named for, or the one you predicted wrong, and rewrite it without the video. The tests judge it | 20 min | VS Code |
| 6. Close | Write three lines: what was decided, why, and what breaks without it. Clear every `// ?`. Compare with the author and tag the episode | 10 min | `notes/ep03.md` |

The new tools are protobuf and ConnectRPC (episode 2), Postgres row-level security (3), NATS JetStream (8), Temporal (13) and ClickHouse (18).

```bash
make up                      # start the stores; tests skip silently without this
make test
git diff author/ep03 --stat  # where your code differs from the author's
git tag ep03
```

One notebook page per episode holds four things:

- Episode number, date and time spent.
- Predictions: yours, the author's, and why they differ.
- Questions you could not answer.
- Rebuild: which piece, pass or fail, and what you forgot.

## When stuck

Debug for 15 minutes at most, then compare that one file with the author's.

```bash
git diff author/ep03 -- path/to/file.go   # find the typo
git show author/ep03:go.mod               # the dependency versions the author uses
```

- **Versions:** when a dependency is added, take its version from the author's `go.mod`, not the latest.
- **Generated code:** type only what the author types, and generate the rest with the same commands he uses.
- **Tests that pass too easily:** without `make up` they skip instead of running.
- **Claude:** once the 15 minutes are up, ask Claude Code to find where your file differs from the author's, with a hint first.

## Using Claude Code

Claude Code is the tutor inside VS Code: you produce first and it responds second. It edits only the `notes` folder and never writes course code.

| Step | Use it? | What to ask |
| --- | --- | --- |
| 1. Recall | Yes | Quiz me on the last episode's three decisions, then check my answers against my notes |
| 2. Primer | Yes, with the official page | Which features of this tool does the next episode use? |
| 3. Type along | No | Keep it closed, except for the 15-minute stuck rule |
| 4. Break | Yes | Here is what I will break and what I predict; judge it after I run it |
| 5. Rebuild | After the 20 minutes | Pick the piece. Afterwards, review my version against the author's |
| 6. Close | Yes | Critique my three lines, answer my `// ?` lines, and ask why not another design |

- **Time:** about 20 minutes of tutor time per episode.
- **Spoilers:** it must not show code from episodes you have not finished.
- **Reasons:** it has not seen the video, so its account of why the author chose something is an inference from the code.
- **New tools:** check what it says against the official documentation.
- **Setup:** these rules live in `CLAUDE.md` at the top of your repository, which Claude Code reads at the start of every session.

## Weekly rhythm

The cap is 5 hours a week, which puts episodes 1–19 at about 57 hours over roughly 15 weeks. Both figures are estimates until episode 1 is timed.

- **Missed weeks** are not made up.
- **Sittings** end at a chapter boundary, after a commit.
- **Every fifth week** has no new episode: rebuild one piece from each of the last four episodes, whether or not it passed the first time.
- **SQL** continues at one 45-minute session a week.

## Checkpoints and exits

Two failed rebuilds in a row mean typing along is not sticking, and the method changes.

| When | What you do |
| --- | --- |
| After episode 4 | Rewrite tenant-scoped transactions in 45 minutes. Draw the services, the stores and who calls whom from memory, then compare with the code |
| After episode 11 | Rewrite the outbox relay in 45 minutes and redraw the system. Decide whether to continue into billing. Your own project starts this week either way |
| After episode 19 | Rewrite the quota check in 45 minutes and redraw the system. Decide separately about Part 2 |
| After the course | Final exam: one weekend, an empty folder, a new small problem and no references. Produce a design, working code, tests and a deployment |

## Git workflow

Work only on `main`. Tags mark where each episode ends; no other branches are needed.

- **Each chapter:** run the tests, then commit with the chapter's name.
- **Each episode:** tag `main` when the episode is closed: `ep01`, `ep02`, and so on.
- **Break step:** undo the experiment with `git restore .`
- **Rebuild step:** `git diff` shows my attempt against the original; `git restore path/to/file.go` brings the original back.
- **Author's code:** the `author` remote is for reading and comparing only. Never push there.

```bash
git add -A && git commit -m "ep01: config and logs"   # end of a chapter
git diff author/ep01 --stat                           # end of an episode: compare with the author
git tag ep01                                          # mark the episode
git push origin main --tags                           # tags are not sent by a plain push
git checkout ep03                                     # go back to the end of an episode
git diff ep03 ep04                                    # what one episode changed
```

## Claude Code prompts

**First session ever**
- This is my first session. Read CLAUDE.md, create notes/progress.md, and check that the author remote and the Docker stack are set up.

**Start of any session**
- Start a session. Tell me where I am and what comes next.
- Continue from where I stopped last time.

**Before an episode**
- Quiz me on episode <N>'s three decisions. Don't show my notes until I've answered.
- Episode <N> introduces <tool>. Which features of it does this episode use? No code from the episode.

**While typing (only after 15 minutes stuck)**
- I've been stuck for 15 minutes on <file>. The error is: <error>. Compare my file with the author's and give me a hint first.
- Compare my go.mod with the author's for this episode and tell me which versions differ.

**After typing an episode**
- I've finished typing episode <N>. Close it with me, one step at a time.
- I'm going to break <thing>. My prediction: <what I expect>. I'll run it and report back; then judge my prediction.
- Pick the piece for my episode <N> rebuild. I'll take 20 minutes; say nothing until I'm back.
- Rebuild done. Review my version against the author's: real differences first, style second.
- Go through my `// ?` lines one at a time. Ask what I think each does before you explain.
- Critique my three lines in notes/ep<NN>.md. Don't rewrite them.
- Ask me two "why not another way?" questions about this episode's design and make me defend my answers.
- Update notes/progress.md for episode <N>: <hours> hours, <right> of <total> predictions right, rebuild <passed/failed>.

**Checkpoints and reviews**
- Episode 1 took me <hours> hours. Correct the time estimate for the rest of the course.
- I've finished episode <4, 11 or 19>. Run the checkpoint: set the 45-minute rewrite, then check my system drawing against the code.
- This is a review week. Pick one piece from each of the last four episodes for me to rebuild.
- Look at my rebuild results in the log. Is typing along working, or should the method change?

**If it starts writing code**
- Stop. Follow CLAUDE.md: hints only, no course code.![alt text](image.png)

## After the course

The course alone does not make you able to design, build, test and deploy a service; your own project does.

- **Own project:** a different domain from the course's uptime monitor, one service and Postgres to start, on a real host with CI.
- **Deployment:** episodes 1–19 do not cover it. Episodes 31–34 cover observability, load, Kubernetes and production readiness, and their video was not confirmed as published on 11 December 2026. Until then, deployment practice comes from your own project.
- **Reusing the code:** copy only the pieces you have rebuilt without the video into your own repository, and maintain them yourself. Do not depend on the course repository: its platform code sits under `internal/`, which other modules cannot import, and it had no tagged releases on 11 December 2026.
