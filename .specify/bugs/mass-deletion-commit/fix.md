# Bug Fix: pushall commits and pushes mass deletions without warning

- **Slug**: mass-deletion-commit
- **Fixed**: 2026-12-18
- **Assessment**: ./assessment.md
- **Status**: applied

## Summary

Deletions are now a first-class case throughout the dirty-changes flow. The
tool counts what a commit would stage, shows removals as their own group
instead of burying them in a truncated mixed list, and refuses to commit a
significant number of them until the user says so for that repository — a
refusal that an "apply to all" answer and the `--dirty commit` flag can no
longer skip past.

## Changes

| File | Change | Notes |
|------|--------|-------|
| `internal/model/status.go` | added | `ChangeKind`, `ChangeSummary`, `ClassifyStatusLine`, `Summarize`, `NeedsDeletionConfirm`, `Headline`; thresholds `DeletionFloor` (25) and `DeletionShare` (0.10); new `DeletionsBlocked` reason |
| `internal/model/model.go` | modified | `Result.Deletions`, `Options.AllowDeletions` |
| `internal/gitx/inspect.go` | added | `TrackedCount` on the client and the `Client` interface, read only when a change removes files |
| `internal/ui/prompts.go` | modified | `describeChanges` leads with the count and lists removals separately; new `ConfirmDeletions` prompt defaulting to No; `maxShow` now applies per group |
| `internal/ui/noninteractive.go` | added | `ConfirmDeletions` never consents on its own; points at `--allow-deletions` |
| `internal/ui/scripted.go` | added | `ConfirmDeletions`, `AllowDeletions`, `DeletionCalls` |
| `internal/run/run.go` | added | `guardDeletions`, called per repository before `AddAll`; records `res.Deletions` |
| `cmd/pushall/flags.go` | added | `--allow-deletions` and its usage line |
| `internal/report/render_text.go` | modified | `deletionNote` appends `(N deletions)` to a commit the tool made |
| `internal/run/run_test.go` | modified | `fakeGit` gained `TrackedCount` |
| `internal/model/status_test.go` | added | classifier and threshold tests |
| `internal/run/deletions_test.go` | added | gate behaviour tests |
| `tests/integration/deletions_test.go` | added | end-to-end regression tests |
| `internal/report/render_text_test.go` | added test | deletion count in the report |

## Diff Highlights

The gate, which runs per repository on every pass — that placement is what
stops an earlier "apply to all" from carrying the waiver along with the choice:

```go
case model.CommitAndPush:
        if !c.IdentityOK { ... }
        sum := model.Summarize(c.DirtyFiles)
        if stop, out := r.guardDeletions(c, sum, res); stop {
                return out
        }
        res.Deletions = sum.Deleted
        if err := r.d.Git.AddAll(r.ctx, c.Path); err != nil {
```

Two thresholds rather than one, so that a small repository losing most of
itself is caught even though it is far below the absolute floor:

```go
case s.Deleted >= DeletionFloor:
        return true
case tracked > 0 && float64(s.Deleted) >= DeletionShare*float64(tracked):
        return true
```

## Tests Added or Updated

- `internal/model/status_test.go::TestClassifyStatusLine` — porcelain v1 codes
  including ` D`, `D `, `AD`, `R  old -> new`, `??`, `UU`, paths with spaces,
  and malformed short lines.
- `::TestSummarizeCountsByKind`, `::TestHeadlineLeadsWithDeletions` — counts and
  the deletions-first headline.
- `::TestNeedsDeletionConfirm` — floor, share, and an unknown tracked count.
- `internal/run/deletions_test.go::TestApplyToAllDoesNotWaiveTheDeletionCheck` —
  the central regression: one dirty answer, three repositories, three separate
  deletion confirmations, nothing committed.
- `::TestMassDeletionNeedsItsOwnConfirmation`, `::TestMassDeletionCommitsWhenConfirmed`
- `::TestSmallRepositoryLosingMostOfItselfIsGated`, `::TestFewDeletionsAreNotGated`
- `::TestDirtyCommitFlagRefusesDeletionsWithoutOptIn`, `::TestDirtyCommitFlagProceedsWithOptIn`
- `tests/integration/deletions_test.go::TestLostWorkingTreeIsNotCommittedWithoutConfirmation`
  — a real repository with 40 tracked files whose working tree is emptied on
  disk; asserts the remote and the local HEAD are both untouched.
- `::TestLostWorkingTreeIsCommittedOnceConfirmed`, `::TestDirtyCommitFlagRefusesALostWorkingTree`
- `internal/report/render_text_test.go::TestReportNamesDeletionsInACommitTheToolMade`

## Local Verification

- `go build ./...` → ok
- `go test ./...` → all packages ok, including the 17 s integration suite
- `go vet ./...` → clean
- `gofmt -l .` → clean

All three commands were run with `GOTOOLCHAIN=go1.26.8`. The toolchain at
`~/.local/go-toolchain/go` (go1.24.7) is missing
`src/syscall/ztypes_darwin_arm64.go` and cannot compile the standard library;
a complete go1.26.8 already present in the module cache was used instead.
Nothing in the project or the user's environment was changed to do this — the
variable was set per command. The default toolchain still needs repairing, and
the fix was therefore not exercised under go1.24.7 specifically.

## Deviations from Assessment

- The assessment flagged the per-repository cost of counting tracked files as a
  risk worth measuring. Rather than drop the share rule, `TrackedCount` is
  called only when a change actually removes files and the user chose to
  commit, so the ordinary path makes no extra git call at all. The integration
  suite showed no measurable change in runtime.
- The assessment proposed exempting threshold-crossing repositories from
  `ApplyToAll`. Rather than special-case the cache, the gate was placed after
  `resolveDirty` so that it simply runs on every repository every time. Same
  effect, nothing to keep in sync.
- `--dry-run` was listed as an alternative and is not implemented here; it
  remains a reasonable follow-up.

## Follow-ups

- Repair or replace the go1.24.7 toolchain, then re-run the suite under it.
- Consider `--dry-run` printing the per-repository diffstat.
- `DeletionFloor` and `DeletionShare` are a first guess. If the confirmation
  turns out to fire on routine work, tune them before users learn to dismiss it
  without reading — a gate people click through is worse than none.
- The report notes deletions for commits the tool made; it still says nothing
  about deletions in commits the user made themselves and the tool merely
  pushed. That is arguably worth surfacing too.
