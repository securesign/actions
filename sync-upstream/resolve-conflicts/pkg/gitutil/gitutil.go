package gitutil

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/securesign/actions/sync-upstream/resolve-conflicts/pkg/conflict"
)

func ConflictingFiles() ([]string, error) {
	out, err := exec.Command("git", "diff", "--name-only", "--diff-filter=U").Output()
	if err != nil {
		return nil, fmt.Errorf("listing conflicting files: %w", err)
	}
	var files []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line != "" {
			files = append(files, line)
		}
	}
	return files, nil
}

func MergeBase() string {
	out, err := exec.Command("git", "merge-base", "HEAD", "MERGE_HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func ShowToFile(ref, outPath string) error {
	out, err := exec.Command("git", "show", ref).Output()
	if err != nil {
		return err
	}
	return os.WriteFile(outPath, out, 0644)
}

func Add(path string) error {
	if err := exec.Command("git", "add", path).Run(); err != nil {
		return fmt.Errorf("git add %s: %w", path, err)
	}
	return nil
}

func ResolveConflicts(kind string, matches func(string) bool, resolve func(string) error) (resolved, failed []string, err error) {
	files, err := ConflictingFiles()
	if err != nil {
		return nil, nil, err
	}
	for _, path := range files {
		if !matches(path) {
			continue
		}
		if err := resolve(path); err != nil {
			status := "SKIP"
			if errors.Is(err, conflict.ErrPartial) {
				status = "PARTIAL"
			}
			fmt.Printf("  %-7s %s (%s: %v)\n", status, path, kind, err)
			failed = append(failed, path)
			continue
		}
		if err := Add(path); err != nil {
			fmt.Printf("  WARN %s: %v\n", path, err)
			failed = append(failed, path)
			continue
		}
		fmt.Printf("  OK   %s (%s)\n", path, kind)
		resolved = append(resolved, path)
	}
	return
}
