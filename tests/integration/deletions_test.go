package integration

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/aarjang/push-all-repo/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fillRepo commits n tracked files so the repository has something to lose.
func fillRepo(t *testing.T, repo string, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("file%02d.txt", i)
		require.NoError(t, os.WriteFile(filepath.Join(repo, name), []byte("x\n"), 0o644))
	}
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-q", "-m", "add files")
}

// emptyWorkingTree removes every tracked file from disk without telling git,
// which is the state that produced the incident this test guards against.
func emptyWorkingTree(t *testing.T, repo string) {
	t.Helper()
	entries, err := os.ReadDir(repo)
	require.NoError(t, err)
	for _, e := range entries {
		if e.Name() == ".git" {
			continue
		}
		require.NoError(t, os.RemoveAll(filepath.Join(repo, e.Name())))
	}
}

// A working tree that lost its files must not be committed and pushed just
// because the user said "commit and push" to the dirty prompt.
func TestLostWorkingTreeIsNotCommittedWithoutConfirmation(t *testing.T) {
	requireGit(t)
	base := t.TempDir()
	remote := mkBareRemote(t, base, "beta")
	repo := mkRepo(t, base, "beta", remote)
	fillRepo(t, repo, 40)
	gitRun(t, repo, "push", "-q", "origin", "main")
	before := remoteHead(t, remote)
	emptyWorkingTree(t, repo)

	h := newHarness()
	h.prompter.Dirty = []model.Decision{{DirtyChoice: model.CommitAndPush, CommitMessage: "chore: bulk push"}}
	h.prompter.AllowDeletions = false
	opts := folderOpts(projectsDir(base))
	opts.Dirty = model.DirtyAsk

	r, _ := h.run(t, context.Background(), opts)

	res := byName(r, "beta")
	assert.Equal(t, model.SkippedByUser, res.Status)
	assert.False(t, res.Committed)
	assert.Equal(t, 1, h.prompter.DeletionCalls, "the removals must be put to the user")
	assert.Equal(t, before, remoteHead(t, remote), "the remote must be untouched")
	assert.Equal(t, before, localHead(t, repo), "no local commit either")
}

// With the removals confirmed, the commit goes through as before.
func TestLostWorkingTreeIsCommittedOnceConfirmed(t *testing.T) {
	requireGit(t)
	base := t.TempDir()
	remote := mkBareRemote(t, base, "beta")
	repo := mkRepo(t, base, "beta", remote)
	fillRepo(t, repo, 40)
	gitRun(t, repo, "push", "-q", "origin", "main")
	emptyWorkingTree(t, repo)

	h := newHarness()
	h.prompter.Dirty = []model.Decision{{DirtyChoice: model.CommitAndPush, CommitMessage: "chore: on purpose"}}
	h.prompter.AllowDeletions = true
	opts := folderOpts(projectsDir(base))
	opts.Dirty = model.DirtyAsk

	r, _ := h.run(t, context.Background(), opts)

	res := byName(r, "beta")
	assert.Equal(t, model.Pushed, res.Status)
	assert.True(t, res.Committed)
	assert.Equal(t, 40, res.Deletions)
	assert.Equal(t, "chore: on purpose", remoteLastMessage(t, remote))
	assert.Equal(t, localHead(t, repo), remoteHead(t, remote))
}

// --dirty commit is the unattended path: it must refuse rather than publish
// removals nobody asked about.
func TestDirtyCommitFlagRefusesALostWorkingTree(t *testing.T) {
	requireGit(t)
	base := t.TempDir()
	remote := mkBareRemote(t, base, "beta")
	repo := mkRepo(t, base, "beta", remote)
	fillRepo(t, repo, 40)
	gitRun(t, repo, "push", "-q", "origin", "main")
	before := remoteHead(t, remote)
	emptyWorkingTree(t, repo)

	h := newHarness()
	opts := folderOpts(projectsDir(base))
	opts.Dirty = model.DirtyCommit

	r, _ := h.run(t, context.Background(), opts)

	res := byName(r, "beta")
	assert.Equal(t, model.NotPushed, res.Status)
	assert.Equal(t, model.DeletionsBlocked, res.Reason)
	assert.Contains(t, res.Detail, "--allow-deletions")
	assert.Equal(t, before, remoteHead(t, remote))
}
