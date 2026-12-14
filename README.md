# viewmd

`viewmd` is a planned local Markdown previewer. The goal is to open a file or browse a directory in the browser, with live refresh and offline rendering, from a single Go binary.

The CLI validates a Markdown file (`.md` or `.markdown`, ignoring case) or directory path. Markdown files larger than 4 MiB trigger a warning but are still read in full. The browser viewer is not available yet; see the [implementation plan](.agents/plans/local-markdown-preview.md) for scope and milestones.

## Development setup

Install Git, Make, and [`prek`](https://prek.j178.dev/) 0.6.0 or later (`brew install prek` on macOS). Then run:

```sh
make setup
make check
```

`make setup` installs the Git pre-commit hook for this checkout. It blocks direct commits to `main` and checks staged files on other branches. Work on a branch and merge through a pull request.

`make check` runs the file checks on all tracked files without the branch restriction. GitHub Actions runs it on pull requests and pushes to `main`. New files must be staged or committed to be included in an all-files run.

The pre-commit hook scans staged changes with Gitleaks; `make check` scans the commit history reachable from `HEAD` instead. The first run needs network access so `prek` can fetch and build the pinned Gitleaks version, downloading a compatible Go toolchain if needed.

Run `make` for available targets. `make fmt` formats strict JSON and fixes whitespace. If either target or the commit hook fixes a file, it exits nonzero: review the changes, rerun the check, and stage any fixes before committing.

Use Go 1.25 or later to run `make test` and `make build`. The binary is written to `bin/`. Run `bin/viewmd --help` for CLI syntax or `bin/viewmd completion --help` for shell completion setup. Node.js and pnpm are not needed until the frontend lands.
