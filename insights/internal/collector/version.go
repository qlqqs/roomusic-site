package collector

import (
	"strings"

	"github.com/qlqq/roomusic-site/insights/internal/heartbeat"
)

// compareNumeric 按数值比较两个十进制数字串，不受整数位宽限制；心跳校验允许预发布标识带前导零。
func compareNumeric(a, b string) int {
	a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		return len(a) - len(b)
	}
	return strings.Compare(a, b)
}

func numeric(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

// comparePre 按语义化版本规则比较预发布标识：数字按数值、数字低于字母、前缀相同时短的更旧。
func comparePre(a, b string) int {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(x) && i < len(y); i++ {
		nx, ny := numeric(x[i]), numeric(y[i])
		var c int
		switch {
		case nx && ny:
			c = compareNumeric(x[i], y[i])
		case nx:
			c = -1
		case ny:
			c = 1
		default:
			c = strings.Compare(x[i], y[i])
		}
		if c != 0 {
			return c
		}
	}
	return len(x) - len(y)
}

// newer 报告 a 是否比 b 新；开发版本排在所有正式版本之后。版本号已由心跳校验保证格式。
func newer(a, b string) bool {
	if a == heartbeat.DevVersion || b == heartbeat.DevVersion {
		return b == heartbeat.DevVersion && a != heartbeat.DevVersion
	}
	coreA, preA, _ := strings.Cut(a, "-")
	coreB, preB, _ := strings.Cut(b, "-")
	na, nb := strings.Split(coreA, "."), strings.Split(coreB, ".")
	for i := range 3 {
		if c := compareNumeric(na[i], nb[i]); c != 0 {
			return c > 0
		}
	}
	if (preA == "") != (preB == "") {
		return preA == ""
	}
	return comparePre(preA, preB) > 0
}
