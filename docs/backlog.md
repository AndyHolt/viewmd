# Backlog

- **Clarify the root-confined path walk.** In `internal/preview/rootpath.go`, extract symlink-target validation and rebasing into a small helper. Keep traversal state, the link limit, and visitor calls in `walkInRoot` so the lookup order stays visible. Preserve behavior: resolve preceding symlinks before interpreting `..`, visit the first missing component, and keep filesystem operations inside the selected root. Add regression coverage for any gaps in the extracted policy.
