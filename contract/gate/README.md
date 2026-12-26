# gate

The test-gate selectors of `internal/gate`: they map the files of a commit to what a test
command should run, and run it. `Go` runs a command over the Go packages a commit touches,
`Node` runs npm scripts of a package directory when a commit touches it. A gate never goes
green by accident: when nothing was tested it exits 3 (`Unchecked`) and says why on stderr.

## Obligations

- **A1** `GoPackages` returns the import paths of the listed packages that own one of the changed files (a Go, test, cgo, ignored or embedded file of the listing), sorted and without duplicates; importers of a touched package are not selected.
- **A2** `GoPackages` ignores empty names, `go.mod` and `go.sum`, and a file that belongs to no listed package selects nothing.
- **A3** `GoPackages` counts a file under a package's `testdata` directory, and a `.go` file directly in a package directory that the listing no longer names (a deleted file), as belonging to that package; a `.go` file in a subdirectory the listing does not know belongs to no package.
- **A4** `GoPackages` compares paths after resolving symlinks, so a root or package directory reached through a symlink, also one that no longer exists, selects the same package as its real path.
- **A5** `Go` without a files list runs `CMD ./...` and returns its exit code.
- **A6** `Go` with a files list prints `gate-go: <import paths>` and runs `CMD <import paths>` for the packages the commit touches, also when the working directory is reached through a symlink.
- **A7** `Go` with a files list that touches no Go package skips: it prints `gate-go: skipped — the commit touches no Go package`, runs nothing and returns 0.
- **A8** `Go` returns the exit code of `CMD`; a command that stops on a signal gives 128 plus the signal number.
- **A9** `Go` returns `Unchecked` (3) with a `gate-go: COULD NOT CHECK — <reason>` line on stderr, and no selection line on stdout, for a missing or empty command after `--`, an unreadable files list, `go` not on PATH, a `go list` failure (whose own stderr is kept) and a command that cannot start.
- **A10** `NodeTouches` reports whether a changed path lies under `dir` on a directory boundary (`web/x` is under `web`, `website/x` is not), whether `dir` is `.` and any path counts, or whether a path equals an `also` path; empty names are ignored.
- **A11** `Node` with a files list that touches nothing under `--dir` (and no `--also` path) skips with `gate-node: skipped — the commit touches nothing[ under DIR]`, returns 0 and runs no npm, before it looks at `node_modules`.
- **A12** `Node` runs the drift scripts first and then the scripts, each as `npm run --silent <script>` in the directory, announces each with `gate-node: <dir> — npm run <script>`, and ends with `gate-node: passed — <scripts>`; without a files list it runs everything.
- **A13** `Node` normalises `--dir` and `--also` (`./web` is `web`) and treats a path with a space as an ordinary path.
- **A14** `Node` stops at the first failing step and returns its exit code; later scripts do not run, also when a drift generator fails.
- **A15** `Node` with a drift script that changes the target (changed, added or removed content, a single file, or a directory reached through a symlink) prints `gate-node: <dir>/<path> was stale; npm run <script> regenerated it — commit the result`, returns 1 and does not run the scripts; a generator that changes nothing passes.
- **A16** `Node` returns `Unchecked` (3) with a `gate-node: COULD NOT CHECK — <reason>` line on stderr and no npm call for every malformed command line (a usage line), an unreadable files list, `node` or `npm` not on PATH, a missing `node_modules` (with a fix hint that quotes the directory for a POSIX shell), an unreadable `package.json`, one without a scripts object, and a script that does not exist.

```covers
internal/gate
```
