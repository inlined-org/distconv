# Working on distconv

distconv bootstraps clean environments where no extraction tools are installed.
Keep the executable self-contained and the CLI predictable for build systems
such as Buck2. Prefer a small, reliable feature set. The current command is
`unarchive`. Archive creation is planned.

## Code and layout

- Use modern Go compatible with the version in `go.mod` (currently 1.27.5).
  Prefer established Go libraries for codecs, parsing and concurrency.
  External Go dependencies are welcome. Avoid requiring external executables
  at runtime. Run `go mod tidy` after dependency changes.
- Keep `main.go` small. Put each command in its own package under `internal/`.
  Keep Cobra registration, `options`, flag defaults and output naming in
  `command.go`. Pass resolved paths to extraction and decompression.
- Put genuinely shared helpers directly in `internal/`. Avoid speculative
  abstractions. Keep package tests alongside the code in `*_test.go` files.
- Declare constants and types at the top of the file. Define helpers before
  callers. Use named constants for defaults, modes and staging names.
- Use concise, meaningful names. Familiar shorthand like `opts`, `src` and
  `dst` is fine. Prefer precise types like `byteSize` over generic names.
- Separate logical blocks with blank lines. Use `+= 1` and `-= 1` instead of
  `++` and `--`. Run `gofmt`. Comments should explain a constraint, decision
  or non-obvious behavior. Omit restatements of the code. Keep observations
  about individual third-party archives in test or integration notes.
- Keep `README.adoc` brief. Keep Usage generic and put examples under command
  subsections. Changelog formatting lives in `cliff.toml` for git-cliff.

## CLI behavior

- Define each underscore flag name once in `command.go`, without the leading
  `--`. Reuse the constants in Cobra registration, diagnostics and tests.
  Treat renames as CLI changes that affect scripts and Buck2 consumers.
- Resolve defaults once in the command layer. Use `defaultLimits()` in Cobra
  and tests that construct `options` directly. Never reinterpret zero as a
  missing value in the extraction layer.
- An explicit `--output` always wins.
  Archives take a directory. Standalone streams take an exact filename in
  an existing directory. Preserve the source and never overwrite existing files.
- Default output sits beside the input. Strip the last extension and an
  optional preceding `.tar`. For example, `pkg.v1.tar.zst` becomes `pkg.v1/`
  and `tool.zst` becomes `tool`. Require an explicit path if inference is unsafe.
- `--format` overrides both filename and content detection. For default naming,
  strip one available suffix per component of the override, regardless of
  spelling. For `pkg.other.bin`, `gz` yields `pkg.other` and `tar.gz` yields `pkg/`.
- Keep `internal.Parse(ctx, filename, override, stream, codecs...)` as the
  single entry point for format resolution. Pass nil for filename-only
  detection. Preserve the original stream position, including nonzero offsets
  and failed probes. An override must bypass content probing entirely.
- Build configured decoders in `internal/unarchive/window.go` and pass them
  to `Parse`. Apply the same settings to probing and extraction. The library's
  default decoder can fail while probing an unrelated inner archive format.
  Keep codec selection in the shared parser and resource policy in the command.
- Check the capabilities needed by each command. Compressed archives implement
  both extraction and compression interfaces, so dispatch to extraction first.
- `--strip_prefix` selects a whole archive subtree and removes its prefix.
  Fail if the prefix is absent or the input is a standalone stream.
- Include the input, format and underlying error in extraction failures.
  Preserve error identity for `errors.Is`. A decoding error can indicate a
  wrong override or a damaged stream. Avoid blaming the override unconditionally.

## Extraction and integrity

- Treat archive paths as untrusted on Linux and Windows. Validate both slash
  styles before cleaning. Reject absolute paths, parent traversal, drive and
  stream syntax, and unsafe Windows aliases. Use `os.Root` for confinement
  and exclusive file creation to prevent overwrites through existing links.
- Support relative symlinks, forward references and chains. Resolve targets
  relative to the link after prefix stripping. A target may use `..` only
  within the output tree. Create links after regular files, verify through
  `os.Root`, and roll back newly created links on failure. Reject escapes,
  dangling links, cycles, hard links and unsupported special entries.
- Stage new archive directories privately beside the destination. Publish by
  rename only after successful extraction and validation. Clean up staging on
  failure so a repaired archive can be retried. Existing directories receive
  files directly. Preserve completed files and remove incomplete writes.
- Reject zero-byte input but accept a properly encoded empty archive.
  TAR can finish before its outer decoder checks the trailer. Read the outer
  stream through EOF after successful extraction and propagate close errors.
  Keep regression tests for missing trailers, bad checksums and retries.
- Use library-provided parallelism. Archive callbacks must finish reading and
  closing an entry before returning. Avoid custom extraction worker pools.

## Resource limits

- Choose defaults for general use. Give unusually demanding inputs explicit
  overrides. Stream data and enforce byte limits on actual writes.

  | Flag | Default | Scope | Zero |
  | --- | ---: | --- | --- |
  | `--max_files` | 100,000 | Regular files and symlinks | Disables |
  | `--max_size` | 10 GiB | Total output bytes | Disables |
  | `--max_file_size` | 2 GiB | Bytes per file | Disables |
  | `--max_window_size` | 64 MiB | Zstandard history or XZ dictionary | Invalid |

- Use `go-humanize` for byte sizes. Reject fractional values that truncate to
  zero. Only the literal `0` disables a byte limit.
- Output limits protect storage. The window limit controls decoder history
  and does not cap process RAM. Validate before narrowing to `uint32`.
  Accept at least 1 KiB and less than 4 GiB, capped at 1 GiB on 32-bit hosts.
- Use `is32Bit` (`math.MaxInt == math.MaxInt32`) for architecture checks.
  Keep Zstandard low-memory mode on 32-bit hosts because doubling a 1 GiB
  window overflows `int`. Set both Zstandard window and memory options to
  cover single-segment frames. Pass the dictionary limit to the XZ reader.

## Build and verification

- Use GNU Make and the default Go cache. If the sandbox blocks cache access,
  request escalation for the relevant Go or Make command. The Go executable
  is overridable with `make build GO=/path/to/go`.
- Run `make check` for native tests, build and CLI smoke test. Run `go vet ./...`.
  Add regression tests for fixes. For platform-sensitive changes, check both
  Linux architectures where supported and cross-build both Windows binaries.

  ```sh
  make check GOARCH=amd64
  make check GOARCH=386
  make build GOOS=windows GOARCH=amd64
  make build GOOS=windows GOARCH=386
  ```

- Cross-compilation does not exercise Windows runtime behavior. Skip symlink
  tests only for Windows permission or missing privilege errors. Report which
  platforms actually ran. Use `scc -i go -M '_test\.go$'` for production counts.
- Test configured codecs with automatic detection and explicit overrides,
  standalone streams and compressed archives. Check limit failures as well
  as successful extraction.
- For an optional large integration test, LLVM 23.1.7 Linux x64 expands to
  about 11.56 GiB with 10,528 regular files and 49 relative symlinks.
  Use `--max_size 16GiB` for both archives. The XZ file uses an 8 MiB
  dictionary. The Zstandard file also needs `--max_window_size 1GiB`.
  Test one archive at a time and clean up temporary outputs to avoid filling
  the build volume.

## Distribution

- Keep build logic in the Makefile. Use `CGO_ENABLED=0`, stripped binaries and
  trimmed paths. Write executables to the repository root. Use `amd64` and
  `386` internally and `x64` and `x86` for artifact names and job labels.
- Support Linux and Windows. Windows CI installs Make with Chocolatey.
  Keep `.github/workflows/build.yml` reusable by `release.yml`. Validate
  workflow changes with actionlint.
- Upload each executable directly with `archive: false`. Cleanroom consumers
  cannot unpack a ZIP. Preserve these names exactly.

  ```text
  distconv-linux-x64
  distconv-linux-x86
  distconv-windows-x64.exe
  distconv-windows-x86.exe
  ```

- Pushing a new tag publishes a GitHub release after all builds succeed.
  Verify all four assets are present and nonempty. For release checksums,
  hash the published binaries and compare with GitHub's asset digests.
  Local builds and published releases can differ.
