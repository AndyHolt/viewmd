# viewmd

`viewmd` previews a single Markdown file or browses a directory in a browser from one Go binary.

```sh
bin/viewmd path/to/notes.md    # Preview one file
bin/viewmd .                   # Browse from the current directory
bin/viewmd --no-open docs/     # Browse docs/ without opening a browser
```

The CLI prints a loopback URL and opens it in your browser unless you pass `--no-open`. If the browser doesn't open, use the printed URL. Keep `viewmd` running while you read; press Ctrl+C to stop it.

Files with `.md` or `.markdown` extensions (ignoring case) are supported. A file selected at startup triggers a warning if it is larger than 4 MiB, but is not truncated. Single-file mode serves only that document.

In directory mode, the sidebar shows Markdown files under the selected root, including hidden directories, and omits empty branches. A root `README` with a supported extension opens by default; otherwise, choose a document. The sidebar stays at the left edge on wide screens. On narrow screens, open the **Documents** menu. Use **Rescan** to update the sidebar after adding, moving, or deleting files. Reloading a document does not rescan the directory.

Document URLs use paths relative to the selected root, such as `/doc/docs/design.md`. You can edit the URL to open another supported document in that root even if it hasn't appeared in the sidebar yet. Go’s standard path redirects handle ordinary dot segments and repeated slashes; encoded separators and dot segments are rejected. Choose the root you want to expose; `viewmd` does not look for a repository root or serve arbitrary files. An explicitly selected symlink can choose a different file or directory. Inside a directory preview, symlinks must stay within the selected root; directory symlinks aren't walked, but direct document URLs through them can work. Absolute symlinks must name the resolved root or use the directory path supplied at launch.

The open Markdown document reloads automatically on save, including when an editor replaces the file. The preview keeps its URL and scroll position where possible. If the file becomes unreadable or disappears, the same tab recovers when it can be read again. If live updates are disconnected or degraded, the viewer reports the problem and retries. Changes to other files, including assets and sidebar entries, do not trigger a reload.

## Markdown content

Use `#heading` links to jump within a document. In directory mode, relative links such as `../notes.md#decisions` can open other Markdown documents inside the selected root. HTTP and HTTPS links navigate only when clicked. Semantic HTML such as `<details>`, `<summary>`, and `<mark>` works; scripts, event handlers, forms, embeds, inline styles, and raw SVG do not.

Use relative paths for Markdown images or HTML `<img>` tags. Directory previews resolve them from the displayed document's directory and keep them inside the selected root. A single-file preview serves only images referenced by the rendered document, within its resolved parent directory or its subdirectories. In-root symlinks work. Local PNG, JPEG, GIF, and WebP images are accepted up to 16 MiB and 32 million pixels; local SVG and `data:` images are not supported. Choose a broader directory root to preview documents that share assets above a narrower root.

The viewer makes no external requests by default. Run `viewmd --allow-remote-images PATH` to let the browser request HTTPS images directly, without a referrer. This contacts the image hosts; `viewmd` does not proxy those requests.

Fenced code blocks labeled `mermaid` render with bundled Mermaid in an isolated frame. Flowcharts and other diagrams supported by the Mermaid Tiny build work offline. Mind maps, architecture diagrams, and KaTeX are not supported. Diagram-level configuration, HTML labels, and interactive links and callbacks are disabled. A diagram that cannot be rendered leaves its source visible with an error.

See the [implementation plan](.agents/plans/local-markdown-preview.md) for scope and milestones.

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
go vet ./...
go test -race ./...  # where the Go race detector is supported
go build -o bin/viewmd .
```

Build the frontend again after changing its source; Go embeds the generated files from `internal/preview/webdist/`. Node.js and pnpm are not needed to run the binary. Run `bin/viewmd --help` for CLI syntax or `bin/viewmd completion --help` for shell completion setup.
