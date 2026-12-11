package conflict

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	input := `line 1
line 2
<<<<<<< HEAD
      - uses: actions/setup-go@aaa111 # v6.4.0
=======
      - uses: actions/setup-go@bbb222 # v6.3.0
>>>>>>> origin/main
line 3`

	f, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if len(f.Sections) != 3 {
		t.Fatalf("got %d sections, want 3", len(f.Sections))
	}

	if f.Sections[0].Text != "line 1\nline 2" {
		t.Errorf("section 0: %q", f.Sections[0].Text)
	}

	if f.Sections[1].Conflict == nil {
		t.Fatal("section 1 should be a conflict")
	}
	if !strings.Contains(f.Sections[1].Conflict.Ours, "v6.4.0") {
		t.Errorf("ours: %q", f.Sections[1].Conflict.Ours)
	}
	if !strings.Contains(f.Sections[1].Conflict.Theirs, "v6.3.0") {
		t.Errorf("theirs: %q", f.Sections[1].Conflict.Theirs)
	}

	if f.Sections[2].Text != "line 3" {
		t.Errorf("section 2: %q", f.Sections[2].Text)
	}
}

func TestParseMultipleConflicts(t *testing.T) {
	input := `before
<<<<<<< HEAD
ours1
=======
theirs1
>>>>>>> origin/main
middle
<<<<<<< HEAD
ours2
=======
theirs2
>>>>>>> origin/main
after`

	f, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	conflicts := f.Conflicts()
	if len(conflicts) != 2 {
		t.Fatalf("got %d conflicts, want 2", len(conflicts))
	}

	if conflicts[0].Ours != "ours1" {
		t.Errorf("conflict 0 ours: %q", conflicts[0].Ours)
	}
	if conflicts[1].Theirs != "theirs2" {
		t.Errorf("conflict 1 theirs: %q", conflicts[1].Theirs)
	}
}

func TestRender(t *testing.T) {
	input := `before
<<<<<<< HEAD
ours
=======
theirs
>>>>>>> origin/main
after`

	f, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	got := f.Render(func(b Block) string {
		return b.Ours
	})

	want := "before\nours\nafter\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLabels(t *testing.T) {
	input := `before
<<<<<<< HEAD
ours
=======
theirs
>>>>>>> origin/main
after`

	f, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	block := f.Conflicts()[0]
	if block.OursLabel != "HEAD" {
		t.Errorf("OursLabel: got %q, want %q", block.OursLabel, "HEAD")
	}
	if block.TheirsLabel != "origin/main" {
		t.Errorf("TheirsLabel: got %q, want %q", block.TheirsLabel, "origin/main")
	}
}

func TestReEmit(t *testing.T) {
	input := `before
<<<<<<< HEAD
ours
=======
theirs
>>>>>>> origin/main
after`

	f, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	got := f.Render(func(b Block) string {
		return b.ReEmit()
	})

	want := "before\n<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> origin/main\nafter\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestReEmitEmptySide(t *testing.T) {
	input := "<<<<<<< HEAD\n=======\ntheirs only\n>>>>>>> origin/main\n"

	f, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	block := f.Conflicts()[0]
	if block.Ours != "" {
		t.Errorf("Ours should be empty, got %q", block.Ours)
	}

	got := f.Render(func(b Block) string {
		return b.ReEmit()
	})

	want := "<<<<<<< HEAD\n=======\ntheirs only\n>>>>>>> origin/main\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestNoConflicts(t *testing.T) {
	input := "line 1\nline 2\nline 3"
	f, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if f.HasConflicts() {
		t.Error("expected no conflicts")
	}
}

func TestResolveFilePreservesSkippedBytes(t *testing.T) {
	known := "<<<<<<< HEAD\r\nkeep-ours\r\n||||||| base\r\noriginal\r\n=======\r\nkeep-theirs\r\n>>>>>>> main\r\n"
	skipped := "<<<<<<< HEAD\r\n\r\nmanual-ours\r\n=======\r\nmanual-theirs\r\n\r\n>>>>>>> main\r\n"
	input := "\r\nbefore\r\n>>>>>>> literal\r\n" + known + "\r\n" + skipped + "tail without newline"
	path := filepath.Join(t.TempDir(), "conflicted")
	if err := os.WriteFile(path, []byte(input), 0644); err != nil {
		t.Fatal(err)
	}
	result, err := ResolveFile(path, func(b Block) (string, bool) {
		return b.Theirs, b.Ours == "keep-ours"
	})
	if err != nil || result != (Result{Resolved: 1, Remaining: 1}) {
		t.Fatalf("ResolveFile: got %+v, %v", result, err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := "\r\nbefore\r\n>>>>>>> literal\r\nkeep-theirs\r\n\r\n" + skipped + "tail without newline"; string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestResolveFileRefusesSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.txt")
	link := filepath.Join(dir, "link.txt")
	if err := os.WriteFile(target, []byte("ordinary content\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create a symlink: %v", err)
	}
	_, err := ResolveFile(link, func(Block) (string, bool) {
		t.Fatal("resolver callback ran for a symlink")
		return "", false
	})
	if err == nil {
		t.Fatal("expected the symlink to be rejected")
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "ordinary content\n" {
		t.Fatalf("target changed: %q, %v", got, err)
	}
	if got, err := os.Readlink(link); err != nil || got != target {
		t.Fatalf("link changed: %q, %v", got, err)
	}
}
