package workspace

import (
	"slices"
	"testing"
)

// .git is left out of every copy. A command of the model that deleted it took the history of the project, and the report said nothing.
func TestAGitFolderThatIsGoneIsTold(t *testing.T) {
	s := newSpace(t, "mkdir -p .git/objects; echo 'ref: refs/heads/main' > .git/HEAD; echo x > a.txt")
	original := s.at(".untildone/original")
	if err := s.SaveOriginal(original); err != nil {
		t.Fatal(err)
	}
	bash(t, s.Root, "echo more > .git/index")
	if changed, lost := s.ChangedSince(original); len(changed)+len(lost) > 0 {
		t.Fatalf("git was used, nothing is lost: %v %v", changed, lost)
	}
	bash(t, s.Root, "rm -rf .git")
	if _, lost := s.ChangedSince(original); !slices.Equal(lost, []string{".git"}) {
		t.Errorf("lost: %v", lost)
	}
	if err := s.Renew(original, []string{"a.txt"}); err != nil { // what a person changed between two runs does not take the note away
		t.Fatal(err)
	}
	if _, lost := s.ChangedSince(original); !slices.Equal(lost, []string{".git"}) {
		t.Errorf("lost after a new run: %v", lost)
	}
}
