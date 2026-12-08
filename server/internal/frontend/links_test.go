package frontend

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// 服务端生成、发给人的链接（邮件、Telegram、支付跳回、邀请）指向前端路由。
// 前端改了路由而服务端没跟上时，这些链接会悄悄落到首页；这里对着两个 router.ts 检查。
var serverLinks = []struct {
	app, path, origin string
}{
	{"admin", "/setup", "server/cmd/patato-server: operator invite"},
	{"admin", "/cli-auth", "server/internal/auth: CLI 设备授权 verification_path"},
	{"admin", "/approvals/:id", "server/internal/notify: Telegram 审批卡片；cli approval approve"},
	{"portal", "/reset-password", "server/internal/api/me.go: 找回密码邮件"},
	{"portal", "/orders/:no", "server/internal/commerce: 支付 return_url"},
	{"portal", "/tickets/:id", "server/internal/api/support.go: 工单回复邮件"},
	{"portal", "/register", "server/internal/api/portal.go: 邀请链接"},
}

// 这些源码位置确实生成上面的链接；链接改了路径时两边一起改。
var linkSources = map[string]string{
	"../../cmd/patato-server/main.go": "/setup?invite=",
	"../auth/auth.go":                 `"/cli-auth?code="`,
	"../notify/telegram.go":           `"/approvals/"`,
	"../api/me.go":                    "/reset-password?token=",
	"../commerce/orders.go":           `"/orders/"`,
	"../api/support.go":               "/tickets/%d",
	"../api/portal.go":                "/register?invite=",
}

func TestServerLinksHaveRoutes(t *testing.T) {
	routes := map[string]map[string]bool{}
	pathRe := regexp.MustCompile(`path:\s*'([^']*)'`)
	for _, app := range []string{"admin", "portal"} {
		b, err := os.ReadFile("../../../web/" + app + "/src/router.ts")
		if err != nil {
			t.Fatal(err)
		}
		routes[app] = map[string]bool{}
		// admin 的子路由写成相对路径（'approvals/:id'），挂在 '/' 下
		for _, m := range pathRe.FindAllStringSubmatch(string(b), -1) {
			p := m[1]
			if !strings.HasPrefix(p, "/") {
				p = "/" + p
			}
			routes[app][p] = true
		}
	}
	for _, l := range serverLinks {
		if !routes[l.app][l.path] {
			t.Errorf("%s route %s is linked by %s but missing from web/%s/src/router.ts", l.app, l.path, l.origin, l.app)
		}
	}
	for file, needle := range linkSources {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), needle) {
			t.Errorf("%s no longer contains %s: update serverLinks", file, needle)
		}
	}
}
