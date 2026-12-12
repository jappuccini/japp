# japp

`japp` is a small command line tool that lets students check out Java lecture
exercises without learning git first. It wraps the
[`jappuccini/java-exercises`](https://github.com/jappuccini/java-exercises)
repository, where every exercise lives on a branch:

- exercise scaffold: `exe/<topic>-NN`
- solution: `sol/<topic>-NN`
- exams: `exe/exams/<name>` / `sol/exams/<name>`

The exercise list is discovered live from the remote, so new exercises show up
without updating the tool.

## Features

- Interactive TUI with topic navigation, filtering, and checkmarks for opened
  (`•`) and finished (`✓`) exercises.
- One-keystroke checkout of an exercise or its solution.
- Reference diff (`exe` vs `sol`) and your own work vs the solution.
- Progress is stored locally and survives re-clones.
- Dirty working-tree protection: commit (`WIP: <id>`), stash, or discard.
  Stashes are remembered per branch and offered again when you return.
- Non-interactive subcommands for scripting.
- Shells out to the system `git`, so it behaves like the git you already know.

## Requirements

- `git` installed and on `PATH`.
- To build from source: Go 1.26 or newer.

Prebuilt binaries and one-line install scripts are planned as part of the
organization's release plumbing and are not included in this repository.

## Install from source

```sh
git clone https://github.com/jappuccini/japp
cd japp
go build -o japp .
# optionally move ./japp somewhere on your PATH
```

Or, for maintainers who already use Go modules:

```sh
go install github.com/jappuccini/japp@latest
```

## First run

```sh
japp
```

On first start, if no exercise repository is found, `japp` asks where to clone
it (`~/japp` by default). The clone path is saved in the config file, so later
runs start directly in the exercise list.

You can also create the clone explicitly:

```sh
japp clone
japp clone /path/to/my/exercises
```

If you run `japp` inside an existing `java-exercises` clone, that clone is used
automatically.

## TUI

```
Topics  →  Exercises  →  Actions
```

- `↑` / `↓` or `k` / `j` — move
- `enter` — open / choose
- `esc` — back (or quit at the topic list)
- `/` — filter; type, then `enter` to apply and `esc` to clear
- `r` — fetch the latest branches and refresh the list
- `q` — quit

Exercise actions:

- **Checkout exercise** — `git switch exe/<id>`
- **View solution** — `git switch sol/<id>`
- **Reference diff** — `git diff origin/exe/<id> origin/sol/<id>`
- **My work vs solution** — `git diff exe/<id> origin/sol/<id>`
- **Mark as done / not done** — toggles your local checkmark

When switching away with uncommitted changes, `japp` asks whether to commit
them as `WIP: <id>`, stash them for later, or discard them. Discarding requires
a second confirmation.

## CLI

```sh
japp                     # launch the interactive UI
japp list                # list topics and exercises
japp checkout <id>       # check out an exercise, e.g. japp checkout oo-08
japp solution <id>       # check out the solution
japp diff <id>           # reference diff: pristine exercise vs solution
japp diff <id> --mine    # your local exe/<id> branch vs the solution
japp clone [path]        # clone the exercise repository
japp refresh             # git fetch
japp done <id>           # mark an exercise as done
japp reset <id>          # unmark an exercise
japp status              # current branch and working-tree state
japp version             # version
```

Exercise IDs are branch suffixes below `exe/`, for example `oo-08`,
`inner-classes-03`, or `exams/wds125-java-2`. Exit code is `0` on success and
non-zero on error.

The interactive UI handles dirty trees with a dialog. Non-interactive
`checkout` and `solution` refuse to switch when the working tree is dirty, so
scripts never lose work silently.

## Configuration and progress

Both files live in the user config directory:

- Linux: `~/.config/japp/`
- macOS: `~/Library/Application Support/japp/`
- Windows: `%AppData%\japp\`

`config.json`:

```json
{
  "repo_url": "https://github.com/jappuccini/java-exercises",
  "clone_path": "/home/student/japp"
}
```

`state.json`:

```json
{
  "progress": {
    "oo-08": { "opened": true, "done": true },
    "arrays-05": { "opened": true, "done": false }
  },
  "stashes": {
    "exe/arrays-05": "4f1c2ab..."
  }
}
```

Progress is keyed by exercise ID, so deleting and re-cloning the repository does
not lose checkmarks. Set `JAPP_CONFIG_DIR` to use a different directory (handy
for tests or multiple profiles).

## Development

```sh
go build ./...
go vet ./...
go test ./...
```

The test suite covers branch parsing and grouping (including the real remote
when it is reachable), the git wrapper against temporary repositories, config
and state persistence, the non-interactive CLI against a local exercise repo,
and the main TUI flows with `teatest`.

Formatting: `gofumpt -w .`.

## Not in scope (v1)

- Submission or grading.
- Pushing to a student's own remote.
- Resetting a published exercise to a newer version after local commits.
- Release binaries, Homebrew/Scoop packaging, and install scripts — these live
  in the organization's release infrastructure.
