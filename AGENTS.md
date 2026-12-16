# Working on viewmd

## Start here

- Read [README.md](README.md) for the current setup and [the implementation plan](.agents/plans/local-markdown-preview.md) for intended behavior and delivery order. The plan is not evidence that a feature exists; check the code and tests before describing current behavior.
- Check `git status --short` before editing. Preserve changes you did not make, and keep each change limited to its stated goal. Record durable scope or design changes in the plan; document implemented behavior in the README.

## Project constraints

- Ship one Go binary with embedded frontend assets. Node.js and pnpm are build-time only. Commit dependency lockfiles and maintained source, not installed dependencies or the compiled bundle.
- Use camelCase for multiword JavaScript and TypeScript source filenames. Name a module that exports a single hook after the hook (for example, `useLivePreview.ts`).
- Use the renderer registry as the single source for supported file extensions, including CLI validation, routing, and tree discovery. Test that every registered format renders.
- Keep filesystem access within the explicitly selected scope and serve only specific loopback routes. Treat document HTML as untrusted and keep default viewing offline. Consult the plan before changing path, symlink, or browser trust boundaries.

## Verification

- Use `make` to discover the current targets. Run `make check` before handing off a change; for new untracked files use `prek run --stage manual --files <paths>` if they have not been staged. Hooks can rewrite JSON and whitespace, so review the resulting diff.
- Add regression tests with behavior changes, especially for filesystem boundaries and live refresh. When the viewer exists, use the plan's acceptance checks for the milestone you are working on; a repository check is not a viewer test.
- In handoff, state which checks actually ran, which did not, and why. Keep unverified behavior distinct from observed results.
