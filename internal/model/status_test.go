package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestClassifyStatusLine(t *testing.T) {
	cases := []struct {
		line string
		kind ChangeKind
		path string
	}{
		{" D gone.txt", ChangeDeleted, "gone.txt"},
		{"D  staged-gone.txt", ChangeDeleted, "staged-gone.txt"},
		{"AD added-then-gone.txt", ChangeDeleted, "added-then-gone.txt"},
		{" M edited.go", ChangeModified, "edited.go"},
		{"M  staged-edit.go", ChangeModified, "staged-edit.go"},
		{"A  brand-new.go", ChangeAdded, "brand-new.go"},
		{"?? untracked.txt", ChangeUntracked, "untracked.txt"},
		{"R  old.go -> new.go", ChangeRenamed, "new.go"},
		{"UU conflict.txt", ChangeOther, "conflict.txt"},
		{" D dir/with space.txt", ChangeDeleted, "dir/with space.txt"},
		{"", ChangeOther, ""},
		{" D", ChangeOther, ""},
	}
	for _, c := range cases {
		kind, path := ClassifyStatusLine(c.line)
		assert.Equal(t, c.kind, kind, "kind of %q", c.line)
		assert.Equal(t, c.path, path, "path of %q", c.line)
	}
}

func TestSummarizeCountsByKind(t *testing.T) {
	s := Summarize([]string{
		" D a.txt", " D b.txt", "D  c.txt",
		" M d.go", "A  e.go", "?? f.txt", "R  g.go -> h.go",
	})
	assert.Equal(t, 3, s.Deleted)
	assert.Equal(t, 1, s.Modified)
	assert.Equal(t, 1, s.Added)
	assert.Equal(t, 1, s.Untracked)
	assert.Equal(t, 1, s.Renamed)
	assert.Equal(t, 7, s.Total)
	assert.Equal(t, []string{"a.txt", "b.txt", "c.txt"}, s.DeletedPaths)
}

func TestHeadlineLeadsWithDeletions(t *testing.T) {
	s := Summarize([]string{" D a.txt", " D b.txt", " M c.go", "A  d.go"})
	assert.Equal(t, "2 deletions, 1 modification, 1 addition", s.Headline())

	one := Summarize([]string{" D only.txt"})
	assert.Equal(t, "1 deletion", one.Headline())

	assert.Empty(t, Summarize(nil).Headline())
}

func TestNeedsDeletionConfirm(t *testing.T) {
	lines := func(n int) []string {
		var out []string
		for i := 0; i < n; i++ {
			out = append(out, " D f.txt")
		}
		return out
	}

	// Nothing removed is never gated, however small the repository.
	assert.False(t, Summarize(lines(0)).NeedsDeletionConfirm(10))
	// A couple of removals in a large repository stays routine.
	assert.False(t, Summarize(lines(2)).NeedsDeletionConfirm(1000))
	// The absolute floor catches a large removal anywhere.
	assert.True(t, Summarize(lines(DeletionFloor)).NeedsDeletionConfirm(100000))
	// The share catches a small repository losing most of itself, which is
	// the case an absolute floor alone would wave through.
	assert.True(t, Summarize(lines(5)).NeedsDeletionConfirm(10))
	// An unknown tracked count still honours the floor.
	assert.False(t, Summarize(lines(5)).NeedsDeletionConfirm(-1))
	assert.True(t, Summarize(lines(DeletionFloor)).NeedsDeletionConfirm(-1))
}
