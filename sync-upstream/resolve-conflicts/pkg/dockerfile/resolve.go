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

var composeDefaultRe = regexp.MustCompile(`^([ \t]*image:[ \t]+)(["']?)\$\{([A-Za-z_][A-Za-z0-9_]*:-)([^{}\s]+)\}(["']?)([ \t].*)?$`)
var alpineSuffixRe = regexp.MustCompile(`^-alpine([0-9]+(?:\.[0-9]+)+)$`)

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
	oursLine, oursDefault := splitComposeDefault(ours)
	theirsLine, theirsDefault := splitComposeDefault(theirs)
	if oursDefault != theirsDefault {
		return "", false
	}
	a := imageLineRe.FindStringSubmatch(oursLine)
	b := imageLineRe.FindStringSubmatch(theirsLine)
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
	order, ok := compareImageTags(oursTag, theirsTag)
	if !ok {
		return "", false
	}
	if order < 0 {
		return theirs, true
	}
	return ours, true
}

func splitComposeDefault(line string) (string, string) {
	parts := composeDefaultRe.FindStringSubmatch(line)
	if parts == nil || parts[2] != parts[5] {
		return line, ""
	}
	return parts[1] + parts[2] + parts[4] + parts[5] + parts[6], parts[3]
}

func compareImageTags(ours, theirs string) (int, bool) {
	a := imageTagRe.FindStringSubmatch(ours)
	b := imageTagRe.FindStringSubmatch(theirs)
	if a == nil || b == nil || a[1] != b[1] {
		return 0, false
	}
	versionOrder := compareImageVersions(a[2], b[2])
	if a[3] == b[3] {
		return versionOrder, versionOrder != 0
	}
	oursAlpine := alpineSuffixRe.FindStringSubmatch(a[3])
	theirsAlpine := alpineSuffixRe.FindStringSubmatch(b[3])
	if oursAlpine == nil || theirsAlpine == nil {
		return 0, false
	}
	alpineOrder := compareImageVersions(oursAlpine[1], theirsAlpine[1])
	if versionOrder*alpineOrder < 0 {
		return 0, false
	}
	if versionOrder == 0 {
		return alpineOrder, alpineOrder != 0
	}
	return versionOrder, true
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
