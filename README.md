# viewmd

`viewmd` previews local Markdown in a browser from a single Go binary.

```sh
bin/viewmd path/to/notes.md
bin/viewmd --no-open path/to/notes.md
```

The CLI prints a loopback URL and opens it in your browser unless you pass `--no-open`. If the browser doesn't open, use the printed URL. Keep `viewmd` running while you read; press Ctrl+C to stop it. Reload the page to read the file again.

Files with `.md` or `.markdown` extensions (ignoring case) are supported. Files larger than 4 MiB at startup trigger a warning but are not truncated. Only the selected document is served. The viewer embeds its assets and does not load images or render raw HTML. Live refresh, image support, and Mermaid are not implemented yet. Passing a directory opens a placeholder until browsing is available. See the [implementation plan](.agents/plans/local-markdown-preview.md) for scope and milestones.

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

To build, install Go 1.25 or later, Node.js 24, and the exact pnpm version in [`web/package.json`](web/package.json). `make test` and `make build` both build the frontend before running Go. For a clean checkout, the equivalent commands are:

```sh
pnpm -C web install --frozen-lockfile
pnpm -C web build
go test ./...
go build -o bin/viewmd .
```

Build the frontend again after changing its source; Go embeds the generated files from `internal/preview/webdist/`. Node.js and pnpm are not needed to run the binary. Run `bin/viewmd --help` for CLI syntax or `bin/viewmd completion --help` for shell completion setup.
