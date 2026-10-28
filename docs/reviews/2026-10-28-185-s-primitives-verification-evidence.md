# 185-S P2 Primitives Verification Evidence (179.009-T)

* Shipment: `185-S` (feature `179-F`, tasks `179.001-T`..`179.009-T`)
* Package: `internal/ops` (`atomicwrite.go`, `containment.go`, `exec.go`, `boundedreader.go`)
* VERIFY changes no behaviour and activates nothing; it is the evidence gate for `186-S`, `178-S`, `180-S`.

## Exported surface consumed by downstream shipments

| Primitive | Signature |
|---|---|
| Atomic write | `AtomicWriteFile(path string, data []byte, perm fs.FileMode) error`; `AtomicWriteFunc(path string, perm fs.FileMode, fill func(io.Writer) error) error` |
| Containment | `ResolveContainedPath(root, candidate string) (string, error)`; `CheckContainedPath(root, candidate string) error`; `ErrPathEscape` |
| Fixed-argv exec | `ExecFixedArgv(ctx, ExecSpec{Allowlist, Argv, Dir, Env}) (ExecResult, error)`; `ErrExecNotAllowed`; `ErrExecShellForbidden` |
| Bounded reader | `ReadBoundedJSON(path, BoundedLimits{MaxBytes, MaxDepth}) ReadResult`; `ParseBoundedJSON(data, path, limits) ReadResult`; `QuarantineRecord{Reason, Path, ByteLen, Detail, Raw}` |

## RED observation (tests authored before implementation)

Command: `go test ./internal/ops/` with only the test files and fixtures present.
Result: build failed with `undefined: BoundedLimits`, `undefined: ReadResult`, `undefined: AtomicWriteFile`,
`undefined: AtomicWriteFunc` (and the containment/exec symbols). Every primitive assertion was therefore
observed failing before any implementation existed (harness-surface: none, so no scaffold stubs were added).

## GREEN observation

Command: `go test -count=1 ./internal/ops/` -> `ok`. `go test -count=1 ./...` -> all packages `ok`.
`go vet ./internal/ops/` and `gofmt -l internal/ops` are clean. No test skipped (symlink and Windows junction
escape cases both executed on the verification host).

## Checkpoint corpus results and known deviation

`TestReadBoundedJSON_FrozenCheckpointCorpus` processes every file in `internal/ops/testdata/checkpoints/`
(12 records) without error or panic: both torn records classify as `QuarantineTruncated` with `ByteLen`
4975 and 5445 and `Raw` retaining every byte; every other record decodes, including three legacy records
lacking `schema_version`.

**Deviation (disclosed, not silently met):** the task text specifies pinning the full 134-record live
corpus. In this checkout `.backlogit/checkpoints` holds only 7 live records and `.backlogit/archive/checkpoints`
is absent, and the two torn originals are not recoverable from the workspace. The frozen fixtures are therefore
7 verbatim live records plus 2 torn records reconstructed to the documented lengths and truncation points
(mid-`context`, mid-`progress`) plus 3 synthetic legacy records. The 134-record pin is deferred as a
captured follow-up (stash entry `05D9FA0F`, `DEFERRED SCOPE EXPANSION`): the
reader contract is total, so the corpus pin can be added by dropping frozen copies into `testdata/checkpoints/`
once the original records are supplied, with no code change.
