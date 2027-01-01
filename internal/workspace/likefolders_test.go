package workspace

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestAFileWithTheNameOfALeftOutFolderIsCopied(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "build"), []byte("mine\n"), 0o755)
	s := New(root, nil, 0)
	where := filepath.Join(root, ".untildone", "original")
	if err := s.SaveOriginal(where); err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(root, "build"))
	if changed, _ := s.ChangedSince(where); !slices.Equal(changed, []string{"build"}) {
		t.Errorf("changed: %v", changed)
	}
	if _, err := s.BackTo(where, filepath.Join(root, ".untildone", "aside"), true); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "build")); string(data) != "mine\n" {
		t.Errorf("came back as %q", data)
	}
}

func TestWhatAPersonDidToSuchAFileBetweenTwoRunsIsSeen(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, ".untildone"), 0o777)
	os.WriteFile(filepath.Join(root, "build"), []byte("first\n"), 0o755)
	s := New(root, nil, 0)
	if err := s.Leave(); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(root, "build"), []byte("mine, later\n"), 0o755)
	if got := s.Between(false); !slices.Equal(got, []string{"build"}) {
		t.Errorf("between: %v", got)
	}
}
