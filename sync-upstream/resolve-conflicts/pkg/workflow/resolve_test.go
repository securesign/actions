package workflow

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/securesign/actions/sync-upstream/resolve-conflicts/pkg/conflict"
)

func TestIsActionBump(t *testing.T) {
	tests := []struct {
		name  string
		block conflict.Block
		want  bool
	}{
		{
			"action bump",
			conflict.Block{
				Ours:   "      - uses: actions/setup-go@aaa # v6.4.0",
				Theirs: "      - uses: actions/setup-go@bbb # v6.3.0",
			},
			true,
		},
		{
			"non-action line",
			conflict.Block{
				Ours:   "      run: echo hello",
				Theirs: "      run: echo world",
			},
			false,
		},
		{
			"mixed",
			conflict.Block{
				Ours:   "      - uses: actions/setup-go@aaa # v6.4.0\n      run: echo hi",
				Theirs: "      - uses: actions/setup-go@bbb # v6.3.0",
			},
			false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsActionBump(tt.block); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestResolveActionBump(t *testing.T) {
	block := conflict.Block{
		Ours:   "      - uses: actions/setup-go@aaa111 # v6.4.0",
		Theirs: "      - uses: actions/setup-go@bbb222 # v6.3.0",
	}

	got := ResolveActionBump(block)
	if !strings.Contains(got, "v6.4.0") {
		t.Errorf("expected v6.4.0 (newer), got %q", got)
	}
}

func TestResolveActionBumpTheirsNewer(t *testing.T) {
	block := conflict.Block{
		Ours:   "      - uses: codecov/codecov-action@aaa # v5.5.2",
		Theirs: "      - uses: codecov/codecov-action@bbb # v6.0.0",
	}

	got := ResolveActionBump(block)
	if !strings.Contains(got, "v6.0.0") {
		t.Errorf("expected v6.0.0 (newer), got %q", got)
	}
}

func TestResolveFile(t *testing.T) {
	input := `name: CI
on: push
jobs:
  test:
    steps:
<<<<<<< HEAD
      - uses: actions/setup-go@aaa111 # v6.4.0
=======
      - uses: actions/setup-go@bbb222 # v6.3.0
>>>>>>> origin/main
      - run: go test ./...
`
	dir := t.TempDir()
	file := filepath.Join(dir, "workflow.yml")
	os.WriteFile(file, []byte(input), 0644)

	err := Resolve(file)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	got, _ := os.ReadFile(file)
	if strings.Contains(string(got), "<<<<<<<") {
		t.Error("conflict markers remain")
	}
	if !strings.Contains(string(got), "v6.4.0") {
		t.Error("expected v6.4.0 in output")
	}
	if !strings.Contains(string(got), "go test") {
		t.Error("non-conflict content missing")
	}
}

func TestResolveFileNonActionConflict(t *testing.T) {
	input := `<<<<<<< HEAD
      run: echo hello
=======
      run: echo world
>>>>>>> origin/main
`
	dir := t.TempDir()
	file := filepath.Join(dir, "workflow.yml")
	os.WriteFile(file, []byte(input), 0644)

	err := Resolve(file)
	if err == nil {
		t.Error("expected error for non-action conflict")
	}
}

func TestPartialResolutionPreservesUnknownConflicts(t *testing.T) {
	action := "<<<<<<< HEAD\n      - uses: actions/setup-go@aaa # v6.4.0\n=======\n      - uses: actions/setup-go@bbb # v6.3.0\n>>>>>>> origin/main\n"
	unknown := "<<<<<<< HEAD\n\n      run: echo hello\n\n=======\n      run: echo world\n\n>>>>>>> origin/main\n"
	unversioned := "<<<<<<< HEAD\n      - uses: actions/checkout@abc\n=======\n      - uses: actions/checkout@def\n>>>>>>> origin/main\n"
	tied := "<<<<<<< HEAD\n      - uses: actions/setup-go@abc # v6.4.0\n=======\n      - uses: actions/setup-go@def # v6.4.0\n>>>>>>> origin/main\n"
	input := "before\n\n" + unknown + action + unversioned + tied + "after\n"
	want := "before\n\n" + unknown + "      - uses: actions/setup-go@aaa # v6.4.0\n" + unversioned + tied + "after\n"
	file := filepath.Join(t.TempDir(), "workflow.yml")
	if err := os.WriteFile(file, []byte(input), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Resolve(file); !errors.Is(err, ErrPartial) {
		t.Fatalf("got %v, want partial result", err)
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestResolveAdjacentActionBumps(t *testing.T) {
	input := "<<<<<<< HEAD\r\n" +
		"      - uses: actions/checkout@aaa # v4.2.1\r\n" +
		"      # shared context\r\n" +
		"      - uses: actions/setup-go@bbb # v6.4.0\r\n" +
		"=======\r\n" +
		"      - uses: actions/checkout@ccc # v4.2.2 (pinned for compatibility)\r\n" +
		"      # shared context\r\n" +
		"      - uses: actions/setup-go@ddd # v6.3.0\r\n" +
		">>>>>>> origin/main\r\n"
	want := "      - uses: actions/checkout@ccc # v4.2.2 (pinned for compatibility)\r\n" +
		"      # shared context\r\n" +
		"      - uses: actions/setup-go@bbb # v6.4.0\r\n"
	file := filepath.Join(t.TempDir(), "workflow.yml")
	if err := os.WriteFile(file, []byte(input), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Resolve(file); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestResolveRejectsMalformedWithoutWriting(t *testing.T) {
	input := "<<<<<<< HEAD\n- uses: actions/setup-go@aaa # v6.4.0\n=======\n- uses: actions/setup-go@bbb # v6.3.0\n>>>>>>> origin/main\n<<<<<<< HEAD\nincomplete\n"
	file := filepath.Join(t.TempDir(), "workflow.yml")
	if err := os.WriteFile(file, []byte(input), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Resolve(file); err == nil {
		t.Fatal("expected malformed conflict error")
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != input {
		t.Errorf("file changed: %q", got)
	}
}

func TestIsActionBumpRejectsDifferentActions(t *testing.T) {
	for _, block := range []conflict.Block{
		{Ours: "- uses: actions/checkout@aaa # v4.0.0", Theirs: "- uses: actions/setup-go@bbb # v6.0.0"},
		{Ours: "- uses: actions/checkout@aaa # v4.0.0\n- uses: actions/setup-go@ccc # v5.0.0", Theirs: "- uses: actions/checkout@bbb # v5.0.0"},
	} {
		if IsActionBump(block) {
			t.Errorf("unsafe conflict accepted: %+v", block)
		}
	}
}

func TestResolveFileRejectsStrayClosingMarker(t *testing.T) {
	input := "name: CI\n>>>>>>> stale\n<<<<<<< HEAD\n" +
		"      - uses: actions/checkout@aaa # v4.2.1\n=======\n" +
		"      - uses: actions/checkout@bbb # v4.2.2\n>>>>>>> incoming\n"
	file := filepath.Join(t.TempDir(), "workflow.yml")
	if err := os.WriteFile(file, []byte(input), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Resolve(file); err == nil || !strings.Contains(err.Error(), "unexpected closing conflict marker") {
		t.Fatalf("unexpected result: %v", err)
	}
	got, err := os.ReadFile(file)
	if err != nil || string(got) != input {
		t.Fatalf("file changed: %q, %v", got, err)
	}
}
