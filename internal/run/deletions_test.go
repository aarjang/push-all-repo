package run

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/aarjang/push-all-repo/internal/model"
	"github.com/aarjang/push-all-repo/internal/ui"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// delGit presents every folder as a repository whose working tree has lost
// `deleted` tracked files.
type delGit struct {
	*fakeGit
	deleted int
}

func (d *delGit) Inspect(ctx context.Context, path string) (model.Candidate, error) {
	c, _ := d.fakeGit.Inspect(ctx, path)
	if !c.IsRepo {
		return c, nil
	}
	c.AheadCount, c.IdentityOK = 0, true
	for i := 0; i < d.deleted; i++ {
		c.DirtyFiles = append(c.DirtyFiles, fmt.Sprintf(" D file%02d.txt", i))
	}
	c.Dirty = len(c.DirtyFiles) > 0
	return c, nil
}

// deletingRun sets up n repositories that each lost `deleted` files.
func deletingRun(t *testing.T, names []string, deleted, tracked int) (*delGit, *ui.ScriptedPrompter, model.Options) {
	t.Helper()
	root := t.TempDir()
	repos := map[string]bool{}
	for _, n := range names {
		require.NoError(t, os.Mkdir(filepath.Join(root, n), 0o755))
		repos[n] = true
	}
	g := &delGit{fakeGit: &fakeGit{repos: repos, tracked: tracked}, deleted: deleted}
	opts := model.DefaultOptions()
	opts.Mode, opts.Path, opts.NoReview, opts.ReportPath = model.FolderOfProjects, root, true, "-"
	return g, ui.NewScripted(), opts
}

func TestMassDeletionNeedsItsOwnConfirmation(t *testing.T) {
	g, p, opts := deletingRun(t, []string{"a"}, 40, 100)
	p.Dirty = []model.Decision{{DirtyChoice: model.CommitAndPush}}
	p.AllowDeletions = false
	var out bytes.Buffer

	r, _ := Run(context.Background(), opts, Deps{Git: g, Prompter: p, Out: &out, Style: ui.PlainStyle()})

	require.Len(t, r.Results, 1)
	assert.Equal(t, model.SkippedByUser, r.Results[0].Status)
	assert.False(t, r.Results[0].Committed, "nothing may be committed once the removals are declined")
	assert.Contains(t, r.Results[0].Detail, "40 deletions")
	assert.Equal(t, 1, p.DeletionCalls)
}

func TestMassDeletionCommitsWhenConfirmed(t *testing.T) {
	g, p, opts := deletingRun(t, []string{"a"}, 40, 100)
	p.Dirty = []model.Decision{{DirtyChoice: model.CommitAndPush, CommitMessage: "wip"}}
	p.AllowDeletions = true
	var out bytes.Buffer

	r, _ := Run(context.Background(), opts, Deps{Git: g, Prompter: p, Out: &out, Style: ui.PlainStyle()})

	require.Len(t, r.Results, 1)
	assert.True(t, r.Results[0].Committed)
	assert.Equal(t, 40, r.Results[0].Deletions)
	assert.Equal(t, 1, p.DeletionCalls)
}

// The regression this whole change exists for: one "apply to all" answer
// used to carry the commit decision into every later repository without
// ever showing what those repositories were about to lose.
func TestApplyToAllDoesNotWaiveTheDeletionCheck(t *testing.T) {
	g, p, opts := deletingRun(t, []string{"a", "b", "c"}, 40, 100)
	p.Dirty = []model.Decision{{DirtyChoice: model.CommitAndPush, ApplyToAll: true}}
	p.AllowDeletions = false
	var out bytes.Buffer

	r, _ := Run(context.Background(), opts, Deps{Git: g, Prompter: p, Out: &out, Style: ui.PlainStyle()})

	require.Len(t, r.Results, 3)
	for _, res := range r.Results {
		assert.Equal(t, model.SkippedByUser, res.Status, res.Candidate.Name)
		assert.False(t, res.Committed, res.Candidate.Name)
	}
	assert.Equal(t, 1, p.DirtyCalls, "apply-to-all still answers the dirty question once")
	assert.Equal(t, 3, p.DeletionCalls, "but every repository is asked about its own removals")
}

func TestSmallRepositoryLosingMostOfItselfIsGated(t *testing.T) {
	// Five removals is far below the absolute floor, but it is half of this
	// repository.
	g, p, opts := deletingRun(t, []string{"a"}, 5, 10)
	p.Dirty = []model.Decision{{DirtyChoice: model.CommitAndPush}}
	p.AllowDeletions = false
	var out bytes.Buffer

	r, _ := Run(context.Background(), opts, Deps{Git: g, Prompter: p, Out: &out, Style: ui.PlainStyle()})

	require.Len(t, r.Results, 1)
	assert.Equal(t, model.SkippedByUser, r.Results[0].Status)
	assert.Equal(t, 1, p.DeletionCalls)
}

func TestFewDeletionsAreNotGated(t *testing.T) {
	g, p, opts := deletingRun(t, []string{"a"}, 2, 1000)
	p.Dirty = []model.Decision{{DirtyChoice: model.CommitAndPush, CommitMessage: "wip"}}
	p.AllowDeletions = false
	var out bytes.Buffer

	r, _ := Run(context.Background(), opts, Deps{Git: g, Prompter: p, Out: &out, Style: ui.PlainStyle()})

	require.Len(t, r.Results, 1)
	assert.True(t, r.Results[0].Committed, "an ordinary change must not be interrupted")
	assert.Equal(t, 0, p.DeletionCalls)
}

func TestDirtyCommitFlagRefusesDeletionsWithoutOptIn(t *testing.T) {
	g, p, opts := deletingRun(t, []string{"a"}, 40, 100)
	opts.Dirty = model.DirtyCommit
	var out bytes.Buffer

	r, _ := Run(context.Background(), opts, Deps{Git: g, Prompter: p, Out: &out, Style: ui.PlainStyle()})

	require.Len(t, r.Results, 1)
	assert.Equal(t, model.NotPushed, r.Results[0].Status)
	assert.Equal(t, model.DeletionsBlocked, r.Results[0].Reason)
	assert.Contains(t, r.Results[0].Detail, "--allow-deletions")
	assert.Equal(t, 0, p.DeletionCalls, "a flag run must not start asking questions")
}

func TestDirtyCommitFlagProceedsWithOptIn(t *testing.T) {
	g, p, opts := deletingRun(t, []string{"a"}, 40, 100)
	opts.Dirty = model.DirtyCommit
	opts.AllowDeletions = true
	var out bytes.Buffer

	r, _ := Run(context.Background(), opts, Deps{Git: g, Prompter: p, Out: &out, Style: ui.PlainStyle()})

	require.Len(t, r.Results, 1)
	assert.True(t, r.Results[0].Committed)
	assert.Equal(t, 40, r.Results[0].Deletions)
	assert.Equal(t, 0, p.DeletionCalls)
}
