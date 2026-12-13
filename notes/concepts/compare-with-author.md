# Comparing my files with the author's

The author's code is the remote `author`, one branch per episode: `author/ep01` is the
code at the end of episode 1. Examples below use `Makefile` and `ep01`; swap in any file
and episode. Commands work in PowerShell and Git Bash, run from the repository root.

## Before anything: get the author's latest branches

```powershell
git fetch author
```

## 1. See the author's version of a file

```powershell
git show author/ep01:Makefile
git show author/ep01:internal/platform/config/config.go
```

Format: `<branch>:<path>`, path from the repository root, forward slashes.

## 2. See the differences in the terminal

```powershell
git diff author/ep01 -- Makefile     # one file
git diff --stat author/ep01          # which files differ, no content
```

`-` lines are the author's, `+` lines are mine.

## 3. Side by side in VS Code (easiest to read)

One-time setup. Without `--global` it applies to this repository only; with it, to all
repositories:

```powershell
git config --global diff.tool vscode
git config --global difftool.vscode.cmd 'code --wait --diff $LOCAL $REMOTE'
git config --global difftool.prompt false     # skip the "Launch 'vscode' [Y/n]?" prompt
```

Then for any file:

```powershell
git difftool author/ep01 -- Makefile
```

Left: the author's version. Right: mine.

## The catch: Git must track my file

Git only compares files it tracks. A file I've typed but never added or committed is
**untracked**, and Git treats my copy as missing.

**Symptoms:**
- `git status --short` shows `?? Makefile`.
- `git diff --stat` shows my file as all deletions (e.g. `17 -----`).
- `git difftool` opens only the author's file (a `git-blob-...` temp file), with nothing
  on my side.

**Fix:**

```powershell
git add -N Makefile     # one file
git add -N .            # everything I've typed
```

`-N` (intent to add) makes Git track the file without staging its contents, so the next
commit is unaffected. Committing after each chapter, as the routine says, avoids this.

## Spoiler rules

- A diff shows the author's **whole** file at the end of the episode, including parts
  not typed yet. Mid-episode, read only up to the point reached.
- Compare a file only after being stuck for 15 minutes; otherwise wait until the
  chapter is done.
- Never look at a branch for an episode not yet started.
