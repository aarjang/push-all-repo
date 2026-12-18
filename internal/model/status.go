package model

import (
	"strconv"
	"strings"
)

// Status is the outcome class of one repository.
type Status int

const (
	Pushed Status = iota
	UpToDate
	NotPushed
	SkippedByUser
	NotProcessed
)

// StatusOrder is the fixed display order of groups in every report.
var StatusOrder = []Status{Pushed, UpToDate, NotPushed, SkippedByUser, NotProcessed}

// Title is the group heading used in reports.
func (s Status) Title() string {
	switch s {
	case Pushed:
		return "Pushed"
	case UpToDate:
		return "Already up to date"
	case NotPushed:
		return "Not pushed"
	case SkippedByUser:
		return "Skipped by user"
	case NotProcessed:
		return "Not processed"
	}
	return "Unknown"
}

func (s Status) String() string { return s.Title() }

// Reason explains why a repository was not pushed.
type Reason int

const (
	ReasonNone Reason = iota
	NotARepo
	NestedRepo
	NoRemote
	NoRemoteLoginRequired
	NoRemoteDeclined
	CreateRepoFailed
	DetachedHead
	OperationInProgress
	IdentityMissing
	CommitFailed
	AuthFailed
	Rejected
	NetworkError
	Timeout
	Interrupted
	GitError
	// AnswerRequired: a prompt was needed but no terminal is attached.
	AnswerRequired
	// DeletionsBlocked: the commit would remove tracked files and the run
	// was not told it may do that.
	DeletionsBlocked
)

// AllReasons lists every Reason except ReasonNone, for tests.
var AllReasons = []Reason{
	NotARepo, NestedRepo, NoRemote, NoRemoteLoginRequired, NoRemoteDeclined,
	CreateRepoFailed, DetachedHead, OperationInProgress, IdentityMissing,
	CommitFailed, AuthFailed, Rejected, NetworkError, Timeout, Interrupted, GitError, AnswerRequired,
	DeletionsBlocked,
}

// Text is the human string for the reason without any detail.
func (r Reason) Text() string {
	switch r {
	case NotARepo:
		return "not a Git repository"
	case NestedRepo:
		return "inside another repository (not a top-level project)"
	case NoRemote:
		return "no remote configured"
	case NoRemoteLoginRequired:
		return "no remote (GitHub login required to create one)"
	case NoRemoteDeclined:
		return "no remote (user declined to create one)"
	case CreateRepoFailed:
		return "could not create GitHub repository"
	case DetachedHead:
		return "no current branch (detached HEAD)"
	case OperationInProgress:
		return "operation in progress"
	case IdentityMissing:
		return "cannot commit: Git identity not configured"
	case CommitFailed:
		return "commit failed"
	case AuthFailed:
		return "authentication failed"
	case Rejected:
		return "push rejected by remote (fetch first / non-fast-forward)"
	case NetworkError:
		return "could not reach remote"
	case Timeout:
		return "push exceeded the timeout"
	case Interrupted:
		return "interrupted by user"
	case GitError:
		return "git error"
	case AnswerRequired:
		return "answer required (no terminal)"
	case DeletionsBlocked:
		return "commit would remove tracked files"
	}
	return ""
}

// TextWith renders the reason together with its detail:
// Timeout → "push exceeded <detail>", OperationInProgress → "<detail> in progress",
// everything else → Text() plus ": <detail>" when detail is non-empty.
func (r Reason) TextWith(detail string) string {
	switch r {
	case Timeout:
		if detail != "" {
			return "push exceeded " + detail
		}
		return r.Text()
	case OperationInProgress:
		if detail != "" {
			return detail + " in progress"
		}
		return r.Text()
	}
	if detail == "" {
		return r.Text()
	}
	return r.Text() + ": " + detail
}

func (r Reason) String() string { return r.Text() }

// ChangeKind classifies one line of `git status --porcelain=v1`.
type ChangeKind int

const (
	ChangeOther ChangeKind = iota
	ChangeModified
	ChangeAdded
	ChangeDeleted
	ChangeRenamed
	ChangeUntracked
)

// DeletionFloor is the number of removed files at which committing stops
// being routine and needs a confirmation of its own.
const DeletionFloor = 25

// DeletionShare is the fraction of a repository's tracked files whose
// removal needs that confirmation even below DeletionFloor, so that losing
// a small repository entirely is caught too.
const DeletionShare = 0.10

// ChangeSummary counts uncommitted changes by kind. It is built from
// porcelain v1 status lines, so it describes exactly what `git add -A`
// would stage.
type ChangeSummary struct {
	Modified  int
	Added     int
	Deleted   int
	Renamed   int
	Untracked int
	Other     int
	Total     int
	// DeletedPaths lists the removed files in the order git reported them.
	DeletedPaths []string
}

// ClassifyStatusLine reports what one porcelain v1 line describes and the
// path it refers to (the destination path for a rename). A line git did not
// format as expected is ChangeOther with an empty path, never a guess.
func ClassifyStatusLine(line string) (ChangeKind, string) {
	if len(line) < 4 {
		return ChangeOther, ""
	}
	x, y := line[0], line[1]
	path := line[3:]
	if i := strings.Index(path, " -> "); i >= 0 {
		path = path[i+4:]
	}
	switch {
	case x == '?' || y == '?':
		return ChangeUntracked, path
	case x == 'R' || y == 'R':
		return ChangeRenamed, path
	case x == 'D' || y == 'D':
		return ChangeDeleted, path
	case x == 'A' || y == 'A':
		return ChangeAdded, path
	case x == 'M' || y == 'M':
		return ChangeModified, path
	}
	return ChangeOther, path
}

// Summarize classifies porcelain v1 status lines into counts by kind.
func Summarize(lines []string) ChangeSummary {
	var s ChangeSummary
	for _, l := range lines {
		kind, path := ClassifyStatusLine(l)
		s.Total++
		switch kind {
		case ChangeModified:
			s.Modified++
		case ChangeAdded:
			s.Added++
		case ChangeDeleted:
			s.Deleted++
			s.DeletedPaths = append(s.DeletedPaths, path)
		case ChangeRenamed:
			s.Renamed++
		case ChangeUntracked:
			s.Untracked++
		default:
			s.Other++
		}
	}
	return s
}

// NeedsDeletionConfirm reports whether committing this change would remove
// enough tracked files to deserve its own confirmation. tracked is the
// repository's tracked-file count, or -1 when it is unknown.
func (s ChangeSummary) NeedsDeletionConfirm(tracked int) bool {
	switch {
	case s.Deleted == 0:
		return false
	case s.Deleted >= DeletionFloor:
		return true
	case tracked > 0 && float64(s.Deleted) >= DeletionShare*float64(tracked):
		return true
	}
	return false
}

// Headline renders the summary as "94 deletions, 1 addition", deletions
// first so that the destructive part of a change is never the part a reader
// has to go looking for. It is empty when there is nothing to report.
func (s ChangeSummary) Headline() string {
	var parts []string
	add := func(n int, one, many string) {
		if n == 1 {
			parts = append(parts, "1 "+one)
		} else if n > 1 {
			parts = append(parts, strconv.Itoa(n)+" "+many)
		}
	}
	add(s.Deleted, "deletion", "deletions")
	add(s.Modified, "modification", "modifications")
	add(s.Added, "addition", "additions")
	add(s.Renamed, "rename", "renames")
	add(s.Untracked, "new file", "new files")
	add(s.Other, "other change", "other changes")
	return strings.Join(parts, ", ")
}
