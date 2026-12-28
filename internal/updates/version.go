package updates

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"
)

// DefaultImageRepo 是官方主程序镜像仓库，更新器默认只接受该仓库的镜像。
const DefaultImageRepo = "ghcr.io/vod-studio/mofubot"

var (
	semverRe = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?$`)
	digestRe = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)
)

// ValidVersion 判断版本号是否为合法的语义化版本（允许可选前缀 v）。
func ValidVersion(v string) bool {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	return len(v) <= 128 && semverRe.MatchString(v)
}

// IsPrerelease 判断版本号是否为预发布版本。
func IsPrerelease(v string) bool {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	m := semverRe.FindStringSubmatch(v)
	return len(m) == 5 && m[4] != ""
}

// ValidImageDigest 校验镜像引用是否属于指定仓库且带合法 sha256 摘要。
func ValidImageDigest(repo, ref string) bool {
	prefix := strings.TrimRight(repo, "/") + "@sha256:"
	if !strings.HasPrefix(ref, prefix) {
		return false
	}
	return digestRe.MatchString("sha256:" + strings.TrimPrefix(ref, prefix))
}

// CompareVersion 按 SemVer 规则比较两个版本号，返回 -1、0 或 1。
// 正式版高于同主次补丁号的预发布版；不合法的段按 0 处理以兼容简写版本号。
func CompareVersion(a, b string) int {
	pa, pb := parseSemver(a), parseSemver(b)
	for i := range 3 {
		if c := cmp.Compare(pa.core[i], pb.core[i]); c != 0 {
			return c
		}
	}
	switch {
	case pa.pre == "" && pb.pre == "":
		return 0
	case pa.pre == "":
		return 1
	case pb.pre == "":
		return -1
	}
	as, bs := strings.Split(pa.pre, "."), strings.Split(pb.pre, ".")
	for i := range min(len(as), len(bs)) {
		if c := comparePrePart(as[i], bs[i]); c != 0 {
			return c
		}
	}
	return cmp.Compare(len(as), len(bs))
}

type semver struct {
	core [3]int
	pre  string
}

func parseSemver(raw string) semver {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "v")
	core, pre, _ := strings.Cut(s, "-")
	var out semver
	out.pre = pre
	for i, part := range strings.Split(core, ".") {
		if i >= 3 {
			break
		}
		out.core[i], _ = strconv.Atoi(part)
	}
	return out
}

func comparePrePart(a, b string) int {
	an, aErr := strconv.Atoi(a)
	bn, bErr := strconv.Atoi(b)
	switch {
	case aErr == nil && bErr == nil:
		return cmp.Compare(an, bn)
	case aErr == nil:
		return -1
	case bErr == nil:
		return 1
	default:
		return cmp.Compare(a, b)
	}
}
