# Bug Assessment: pushall commits and pushes mass deletions without warning

- **Slug**: mass-deletion-commit
- **Created**: 2026-12-18
- **Source**: pasted text (no URL supplied, so no fetch was performed)
- **Verdict**: valid
- **Severity**: critical

## Report (verbatim or summarized)

A run of `pushall` on 2026-12-17 produced commit `59af3f3`, message
`chore: bulk push on 2026-12-17 13:07`, in the tool's own repository on branch
`fix/review-empty-selection`. The commit deleted 94 tracked files: the entire Go
source tree under `cmd/` and `internal/`, `go.mod`, `go.sum`, `README.md`,
`LICENSE`, `.github/workflows/ci.yml`, `.goreleaser.yaml`, and the whole Spec Kit
installation (`.specify/templates/`, `.specify/scripts/bash/`, the bug extension,
`constitution.md`, and nine `speckit-*` skills under `.claude/skills/`). It also
added `.specify/feature.json`, which `.specify/.gitignore` excludes — possible
only because the same commit removed that ignore file. The commit was pushed to
`origin/fix/review-empty-selection`. It has since been reverted by `dcc3993`, so
no content was lost.

## Symptom

When a repository's working tree is missing files that git still tracks,
`pushall`'s "Commit all changes and push" path stages those absences with
`git add -A`, commits them, and pushes — turning a local, recoverable file-loss
accident into a published commit that removes the files for everyone. The user
is never told that the pending change consists of deletions, nor how many.

Expected: a run that would delete tracked files names that fact plainly and
requires a deliberate, separate confirmation before committing, and certainly
before pushing.

## Reproduction

1. In a git repository with a remote, delete a large number of tracked files
   from the working tree by any means outside git (the tool itself never deletes
   anything — see "Ruled out" below).
2. Run `pushall` over the parent folder and keep that repository in the review list.
3. At `<name> has uncommitted changes`, choose **Commit all changes and push**.
4. Accept the default commit message.
5. The deletions are committed and pushed.

Verified at the git level in a throwaway fixture: with three tracked files
removed from disk and one modified, `git status --porcelain=v1` reports
` D f1.txt`, ` D f2.txt`, ` M f3.txt`, ` D sub/keep.txt`, and `git add -A`
followed by `git commit` records all three deletions. The binary itself could
not be run during this assessment — see "Open Questions".

## Suspected Code Paths

- `internal/gitx/mutate.go:16` — `AddAll` runs `git add -A`, which stages
  deletions as readily as edits. This is the mechanism by which absent files
  become recorded removals.
- `internal/run/run.go:320` — the `CommitAndPush` branch calls `AddAll` then
  `Commit` with no inspection of what is being staged. Nothing between the
  user's answer and the commit distinguishes an edit from a deletion.
- `internal/ui/prompts.go:133` — `const maxShow = 15`. The dirty prompt renders
  at most 15 status lines and collapses the rest into `… and N more`. For this
  incident 95 entries existed, so 80 were hidden. The 15 that were shown were
  all ` D` lines, but nothing in the prompt labels them as deletions, counts
  them, or styles them differently from modifications.
- `internal/run/run.go:399` (`resolveDirty`) with `internal/ui/prompts.go:173`
  (`ApplyToAll`) — a single "Yes, apply to all" answer is cached in
  `runner.dirtyAll` (`internal/run/run.go:49`) and replayed for every remaining
  dirty repository without showing their file lists. One keystroke can therefore
  commit mass deletions across many repositories in one run.
- `internal/run/run.go:401` — `--dirty commit` skips the prompt entirely, giving
  a fully non-interactive path to the same outcome with no visibility at all.
- `internal/run/run.go:392` — `defaultMessage` formats
  `"chore: bulk push on " + time.Format("2006-01-02 15:04")`, which matches the
  incident commit message exactly and confirms the commit originated from this
  code path rather than from a manual git invocation.
- `internal/report/render_text.go:81` — the after-the-fact report prints only
  `committed by tool: "<message>"`. It never reports how many files the commit
  touched or that any were removed, so the damage is not visible afterwards either.

## Root Cause Hypothesis

Confidence: **high** for the tool's contribution; the trigger is a separate
question.

`pushall` treats "uncommitted changes" as a single undifferentiated category.
It stages with `git add -A`, shows at most 15 raw porcelain lines, and offers one
answer that can be applied to every remaining repository. Deletions are the most
destructive thing a commit can contain and the hardest to notice in a truncated
` D`-prefixed list, yet they receive no special handling anywhere in the flow —
not in the prompt, not before the commit, not before the push, and not in the
report. The tool therefore faithfully published a working-tree state that the
user had not inspected and would not have approved.

**Ruled out**: `pushall` did not delete the files. The only git subcommands it
invokes are `add -A`, `commit -m`, `push`, `--version`, and read-only
`status`/`rev-parse` style inspection (`internal/gitx/mutate.go`,
`internal/gitx/inspect.go`), and `internal/gitx/forbidden_test.go:15` asserts
that `reset`, `rebase`, `checkout`, `switch`, `clean`, and `stash` never appear.
Nothing in the codebase writes to or removes working-tree files. The repository's
reflog shows a single entry at the time of the incident — `commit:` at
2026-12-17 13:10:11 — with no checkout, reset, or clean before it.

**Undetermined**: what removed the 94 files from disk between 2026-11-17 and
2026-12-17. That event happened outside git and outside this tool. One possibly
related observation, recorded as data rather than as a conclusion: the Go
toolchain at `~/.local/go-toolchain/go` is currently missing exactly one file,
`src/syscall/ztypes_darwin_arm64.go`, while every other `darwin_arm64` file in
the standard library is present. Scattered single-file loss in an unrelated
directory on the same machine is consistent with a storage or cleanup event
rather than with anything either tool did, but this assessment does not
establish a link.

## Proposed Remediation

**Preferred**: make deletions a first-class, explicitly confirmed case.

Add a classifier over `Candidate.DirtyFiles` (`internal/model/model.go:101`)
that parses porcelain v1 status codes into counts by kind — modified, added,
deleted, renamed, untracked. Feed that summary into the dirty prompt so it leads
with a line such as `94 deletions, 1 addition` before any file list, and never
let the `maxShow` truncation hide the fact that deletions exist: when deletions
are present, show them as their own group with their own count, above the
truncation boundary.

Then gate the destructive case. When a run would commit deletions above a
threshold — a sensible default being any deletion exceeding some share of the
repository's tracked files, say 10%, or an absolute floor such as 25 files —
require a second, explicit confirmation that states the number and cannot be
satisfied by the earlier answer. Exclude such repositories from `ApplyToAll`:
a blanket "apply to all" should carry forward the *choice*, not the waiver of a
safety check, so any repository whose dirty set crosses the threshold must be
asked about individually. Make `--dirty commit` refuse to commit across that
threshold unless a new, separate flag (`--allow-deletions`, say) is also passed,
so that scripted use has to opt in deliberately rather than inherit the risk.

Finally, record the shape of the commit in the result so the report can say
`committed by tool: "<message>" (94 deletions)` rather than only echoing the
message.

**Alternatives**:

- Stage without deletions (drop `-A` in favour of a path-restricted add) so that
  removals are simply never committed by the tool. Trade-off: intentional
  deletions then silently fail to be pushed and the repository stays dirty,
  which is surprising in the opposite direction and probably worse.
- Add a `--dry-run` that prints the diffstat each repository would commit. Useful
  on its own, but it protects only the users who think to run it first, so it
  complements the gate rather than replacing it.

**Files likely to change**:
- `internal/model/status.go` — the status-line classifier and its counts.
- `internal/model/model.go` — carry the summary on `Candidate`; extend `Result`
  with the committed-change shape.
- `internal/ui/prompts.go` — lead with the summary, group deletions, add the
  second confirmation.
- `internal/run/run.go` — apply the threshold in `resolveDirty`/`processOne`;
  exempt threshold-crossing repositories from `dirtyAll`.
- `cmd/pushall/flags.go` — the `--allow-deletions` opt-in for `--dirty commit`.
- `internal/report/render_text.go`, `internal/report/render_markdown.go` — report
  the deletion count.
- `internal/ui/scripted.go`, `internal/ui/noninteractive.go` — keep the test and
  non-interactive prompters in step with the new prompt contract.

**Tests to add or update**:
- Classifier unit tests over porcelain v1 fixtures covering ` D`, `M `, `??`,
  `R ` and rename-with-arrow lines.
- A `internal/run` test proving that a candidate whose dirty set crosses the
  threshold is asked again even when `ApplyToAll` is set.
- A `internal/run` test proving `--dirty commit` refuses without
  `--allow-deletions` and proceeds with it.
- An integration test under `tests/integration/` that deletes tracked files in a
  fixture repository, runs the tool, and asserts no commit is created without
  the explicit confirmation — the regression test for this incident.
- A report rendering test asserting the deletion count appears.

## Risks & Considerations

- **Behaviour change for existing scripted users**: anyone relying on
  `--dirty commit` to push deletions will start getting a refusal. This is the
  intended correction, but it belongs in the release notes and arguably warrants
  a minor version bump.
- **Threshold tuning**: too low and the gate becomes noise that users learn to
  click through, which would leave them less safe than before; too high and it
  misses smaller but still damaging deletions. The percentage-with-floor shape
  above is a starting point, not a settled answer.
- **Counting tracked files** to compute a percentage costs an extra git call per
  dirty repository; in a bulk run over many repositories that is worth measuring
  before committing to the percentage form.
- **Prompt real estate**: the existing 15-line cap exists because terminal space
  is finite. Grouping by kind must not reintroduce an unbounded list.
- **No security or migration impact**; no public API to break beyond the CLI
  surface noted above.

## Open Questions

- [NEEDS CLARIFICATION: what removed the 94 files from disk? Without knowing,
  this assessment can only harden the tool against publishing such a state, not
  prevent the state from arising.]
- [NEEDS CLARIFICATION: was this run interactive or driven by `--dirty commit`?
  The two paths differ in what the user could have seen, and the answer changes
  which mitigation matters most. The default commit message was used in either
  case, so the message alone does not settle it.]
- [NEEDS CLARIFICATION: did the same run commit deletions in any other
  repository? `ApplyToAll` makes this possible, and only the run's report —
  which was not retained — would show it.]
- The binary could not be built or exercised during this assessment: the Go
  toolchain at `~/.local/go-toolchain/go` is missing
  `src/syscall/ztypes_darwin_arm64.go`, so compilation fails inside the standard
  library. The reproduction above was therefore confirmed at the git level only.
  The end-to-end reproduction should be run once the toolchain is repaired.
