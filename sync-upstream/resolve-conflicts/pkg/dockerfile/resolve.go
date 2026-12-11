package dockerfile

import (
	"cmp"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/securesign/actions/sync-upstream/resolve-conflicts/pkg/conflict"
	"github.com/securesign/actions/sync-upstream/resolve-conflicts/pkg/gitutil"
)

var imageVersionRe = regexp.MustCompile(`(?:FROM|image:)\s+\S+:v?([0-9]+\.[0-9]+(?:\.[0-9]+)*)(?:[@\s\-]|$)`)

func IsMatch(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	return strings.HasPrefix(base, "dockerfile") || strings.HasPrefix(base, "docker-compose") ||
		(strings.HasPrefix(base, "compose.") && (strings.HasSuffix(base, ".yml") || strings.HasSuffix(base, ".yaml")))
}

func ResolveAll() (resolved, failed []string, err error) {
	return gitutil.ResolveConflicts("dockerfile", IsMatch, Resolve)
}

func ExtractImageVersion(content string) string {
	m := imageVersionRe.FindStringSubmatch(content)
	if m == nil {
		return ""
	}
	return m[1]
}

var imageLineRe = regexp.MustCompile(`^([ \t]*(?:FROM[ \t]+(?:--platform=[^ \t]+[ \t]+)?|image:[ \t]+))(["']?)([a-zA-Z0-9./:_-]+)(?:@([a-zA-Z][a-zA-Z0-9+_.-]*:[a-zA-Z0-9=_-]+))?(["']?)([ \t].*)?$`)
var imageTagRe = regexp.MustCompile(`^(v?)([0-9]+(?:\.[0-9]+)+)(-[a-zA-Z0-9_.-]+)?$`)

func Resolve(inputPath string) error {
	result, err := conflict.ResolveFile(inputPath, func(block conflict.Block) (string, bool) {
		return conflict.ResolveLines(block, resolveImageLine)
	})
	if err != nil {
		return err
	}
	return result.UnresolvedError("image version")
}

func resolveImageLine(ours, theirs string) (string, bool) {
	a := imageLineRe.FindStringSubmatch(ours)
	b := imageLineRe.FindStringSubmatch(theirs)
	if a == nil || b == nil || a[1] != b[1] || a[2] != b[2] ||
		a[2] != a[5] || b[2] != b[5] || a[6] != b[6] ||
		(a[4] == "") != (b[4] == "") {
		return "", false
	}

	oursImage, oursTag := splitImageTag(a[3])
	theirsImage, theirsTag := splitImageTag(b[3])
	if oursImage != theirsImage {
		return "", false
	}
	if oursTag == theirsTag {
		return ours, true
	}

	oursVer := imageTagRe.FindStringSubmatch(oursTag)
	theirsVer := imageTagRe.FindStringSubmatch(theirsTag)
	if oursVer == nil || theirsVer == nil || oursVer[1] != theirsVer[1] || oursVer[3] != theirsVer[3] {
		return "", false
	}
	if compareImageVersions(oursVer[2], theirsVer[2]) < 0 {
		return theirs, true
	}
	return ours, true
}

func splitImageTag(ref string) (image, tag string) {
	colon := strings.LastIndexByte(ref, ':')
	if colon > strings.LastIndexByte(ref, '/') {
		return ref[:colon], ref[colon+1:]
	}
	return ref, ""
}

func compareImageVersions(a, b string) int {
	for a != "" || b != "" {
		var aa, bb string
		aa, a, _ = strings.Cut(a, ".")
		bb, b, _ = strings.Cut(b, ".")
		aa, bb = strings.TrimLeft(aa, "0"), strings.TrimLeft(bb, "0")
		if n := cmp.Compare(len(aa), len(bb)); n != 0 {
			return n
		}
		if n := strings.Compare(aa, bb); n != 0 {
			return n
		}
	}
	return 0
}
