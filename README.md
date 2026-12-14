# viewmd

`viewmd` is a planned local Markdown previewer. The goal is to open a file or browse a directory in the browser, with live refresh and offline rendering, from a single Go binary.

There is no runnable viewer yet. See the [implementation plan](.agents/plans/local-markdown-preview.md) for scope and delivery milestones.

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

Viewer build and test targets, and their Go, Node.js, and pnpm requirements, will be added alongside the application code.
