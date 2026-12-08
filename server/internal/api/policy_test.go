package api

import (
	"strings"
	"testing"

	"github.com/momaek/patato/server/internal/change"
	"github.com/momaek/patato/server/internal/ops"
)

// 这些操作涉及钱或不可逆，声明的最低等级必须是敏感：只能发起，人批准后才执行。
// 想把其中一项降级，先改这里并说明原因。
var mustBeSensitive = []string{
	// 钱
	"order.refund", "order.mark_paid", "coupon.create", "referral.settings", "referral.release",
	// 不可逆
	"node.delete", "user.delete", "plan.delete", "route.delete", "entry.delete", "entry.disable",
	// 外发用户数据、常驻自动执行
	"webhook.create", "automation.create",
}

// 不挂变更计划的管理写接口。新增一条之前想清楚：它绕过了 dry_run、审批和审计。
var writesWithoutPlan = map[string]string{
	"GET /api/v1/nodes/{id}/install-cmd":    "只生成命令，含密钥所以要可写 token",
	"GET /api/v1/machines/{id}/install-cmd": "只生成命令，含注册码所以要可写 token",
	"POST /api/v1/changes/{id}:apply":       "执行已预演的计划，风险等级由计划决定",
}

// TestOperationRisk 保证路由表里写接口的风险等级就是操作声明的等级，每个操作都有接口，
// 涉及钱和不可逆的操作是敏感。
func TestOperationRisk(t *testing.T) {
	declared := map[string]change.Risk{}
	for _, op := range ops.All(nil) {
		declared[op.Kind()] = op.Risk()
	}
	for _, k := range mustBeSensitive {
		r, ok := declared[k]
		if !ok {
			t.Errorf("%s: no such operation", k)
		} else if r != change.Sensitive {
			t.Errorf("%s must be declared sensitive, got %s", k, r)
		}
	}
	routed := map[string]bool{}
	for _, r := range (&Server{}).routes() {
		key := r.Method + " " + r.Path
		if r.Op != "" {
			routed[r.Op] = true
			if d, ok := declared[r.Op]; !ok {
				t.Errorf("%s: operation %s not in ops.All", key, r.Op)
			} else if string(d) != r.Risk {
				t.Errorf("%s: route risk %s, operation %s declares %s", key, r.Risk, r.Op, d)
			}
		}
		if r.Access == accessAdmin && r.Risk != "read" && r.Op == "" {
			if _, ok := writesWithoutPlan[key]; !ok {
				t.Errorf("%s: admin write without a change-plan operation (add x-operation, or justify in writesWithoutPlan)", key)
			}
		}
	}
	for k := range declared {
		if !routed[k] {
			t.Errorf("operation %s has no route", k)
		}
	}
}

// TestHumanOnlyRoutes 保证批准审批、发送工单回复只接受运营者会话：CLI / Agent token 只能发起和草拟。
func TestHumanOnlyRoutes(t *testing.T) {
	for _, r := range (&Server{}).routes() {
		humanOnly := strings.HasPrefix(r.Path, "/api/v1/approvals/{id}:") || strings.HasSuffix(r.Path, ":reply") ||
			strings.HasPrefix(r.Path, "/api/v1/auth/cli/grants/{id}:approve")
		if humanOnly && r.Access != accessOperator {
			t.Errorf("%s %s must be %s, got %s", r.Method, r.Path, accessOperator, r.Access)
		}
	}
}
