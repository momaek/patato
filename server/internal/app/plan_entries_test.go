package app

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// TestPlanEntrySelection 套餐只下发节点的部分入口：挂套餐时选入口 → 订阅只含选中的 → 新加的入口不自动出现 →
// 修改选择、恢复全部 → 删除选中的最后一个入口后这个套餐不再下发节点（不会退回成全部入口），另一个套餐不受影响。
func TestPlanEntrySelection(t *testing.T) {
	env := newRelayEnv(t) // la-01 在线、挂在 premium（3 名用户），下发全部入口
	h := env.h
	ctx := context.Background()

	// 第二个套餐和它的一名用户
	expect(t, h.api("POST", "/api/v1/plans", map[string]any{"code": "relay", "name": "中转", "transfer_gb": 100, "device_limit": 1}), 200)
	r := h.api("POST", "/api/v1/users", map[string]any{"email": "r1@example.com", "plan": "relay", "password": "password-123", "days": 30})
	expect(t, r, 200)
	u, err := h.a.Store.GetUserByEmail(ctx, "r1@example.com")
	if err != nil {
		t.Fatal(err)
	}
	relayTok := u.SubToken

	// 两个自定义入口（再加上自动登记的直连入口）
	addEntry := func(addr string, port int, suffix string) int64 {
		t.Helper()
		r := h.api("POST", "/api/v1/nodes/la-01/entries", map[string]any{"address": addr, "port": port, "suffix": suffix})
		expect(t, r, 200)
		var id int64
		fmt.Sscan(r.str("result.entry_id"), &id)
		return id
	}
	a := addEntry("a.example.com", 41001, "A")
	b := addEntry("b.example.com", 41002, "B")

	// 没有登记入口的节点不能选
	expect(t, h.api("POST", "/api/v1/nodes:provision", map[string]any{
		"template": "jp-premium", "address": "x.example.com", "host": "x-01", "plans": []string{"premium"}, "backend": "uniproxy",
	}), 200)
	r = h.api("POST", "/api/v1/nodes/x-01:attach", map[string]any{"plan": "relay", "entries": []int64{a}, "dry_run": true})
	expect(t, r, 409)
	// 别的节点的入口、空选择都拒绝
	expect(t, h.api("POST", "/api/v1/nodes/la-01:attach", map[string]any{"plan": "relay", "entries": []int64{999999}, "dry_run": true}), 404)
	expect(t, h.api("POST", "/api/v1/nodes/la-01:attach", map[string]any{"plan": "relay", "entries": []int64{}, "dry_run": true}), 400)

	// 挂到「中转」，只下发 A
	r = h.api("POST", "/api/v1/nodes/la-01:attach", map[string]any{"plan": "relay", "entries": []int64{a}, "dry_run": true})
	expect(t, r, 200)
	if !strings.Contains(r.raw2(), "· A") || strings.Contains(r.raw2(), "· B") {
		t.Fatalf("attach dry run must list the selected entry: %s", r.raw)
	}
	expect(t, h.api("POST", "/api/v1/changes/"+r.str("change_id")+":apply", nil), 200)

	sub := env.sub(relayTok, "clash-verge/v1.7")
	if !strings.Contains(sub, "a.example.com") || strings.Contains(sub, "b.example.com") || strings.Contains(sub, "la.example.com") {
		t.Fatalf("relay plan must only see entry A:\n%s", sub)
	}
	sub = env.sub(env.subTokens[0], "clash-verge/v1.7")
	if !strings.Contains(sub, "a.example.com") || !strings.Contains(sub, "b.example.com") || !strings.Contains(sub, "la.example.com") {
		t.Fatalf("premium still sees all entries:\n%s", sub)
	}
	r = h.api("GET", "/api/v1/nodes/la-01", nil)
	expect(t, r, 200)
	if !strings.Contains(r.raw2(), fmt.Sprintf(`"code":"relay","name":"中转","entries":[%d]`, a)) ||
		!strings.Contains(r.raw2(), `"code":"premium","name":"高级","entries":null`) {
		t.Fatalf("node view plans: %s", r.raw)
	}
	// 套餐详情列出每个节点下发的入口：中转只有 A，高级是全部入口
	r = h.api("GET", "/api/v1/plans/relay", nil)
	expect(t, r, 200)
	if !strings.Contains(r.raw2(), `"all_entries":false`) || !strings.Contains(r.raw2(), "a.example.com") || strings.Contains(r.raw2(), "b.example.com") {
		t.Fatalf("relay plan detail entries: %s", r.raw)
	}
	r = h.api("GET", "/api/v1/plans/premium", nil)
	expect(t, r, 200)
	if !strings.Contains(r.raw2(), `"all_entries":true`) || !strings.Contains(r.raw2(), "a.example.com") || !strings.Contains(r.raw2(), "b.example.com") {
		t.Fatalf("premium plan detail entries: %s", r.raw)
	}

	// 新入口只出现在下发全部入口的套餐里；影响面只算 premium 的 3 人
	r = h.api("POST", "/api/v1/nodes/la-01/entries", map[string]any{"address": "c.example.com", "port": 41003, "suffix": "C", "dry_run": true})
	expect(t, r, 200)
	if r.str("impact.users") != "3" || !strings.Contains(r.raw2(), "不会出现新入口") {
		t.Fatalf("entry add impact: %s", r.raw)
	}
	expect(t, h.api("POST", "/api/v1/changes/"+r.str("change_id")+":apply", nil), 200)
	if strings.Contains(env.sub(relayTok, "clash-verge/v1.7"), "c.example.com") {
		t.Fatal("new entry must not appear in a plan with a selection")
	}

	// 改成 A + B
	expect(t, h.api("POST", "/api/v1/nodes/la-01:set-entries", map[string]any{"plan": "relay", "entries": []int64{b, a}}), 200)
	sub = env.sub(relayTok, "clash-verge/v1.7")
	if !strings.Contains(sub, "a.example.com") || !strings.Contains(sub, "b.example.com") || strings.Contains(sub, "c.example.com") {
		t.Fatalf("relay plan must see A and B:\n%s", sub)
	}
	expect(t, h.api("POST", "/api/v1/nodes/la-01:set-entries", map[string]any{"plan": "relay", "entries": []int64{a, b}}), 409) // 没有变化
	expect(t, h.api("POST", "/api/v1/nodes/x-01:set-entries", map[string]any{"plan": "relay", "entries": nil}), 409)            // 没挂

	// 恢复全部再改回只有 B
	expect(t, h.api("POST", "/api/v1/nodes/la-01:set-entries", map[string]any{"plan": "relay", "entries": nil}), 200)
	if !strings.Contains(env.sub(relayTok, "clash-verge/v1.7"), "c.example.com") {
		t.Fatal("all entries after reset")
	}
	expect(t, h.api("POST", "/api/v1/nodes/la-01:set-entries", map[string]any{"plan": "relay", "entries": []int64{b}}), 200)

	// 删除 B：中转套餐只选了它，删除后不下发这个节点，也不退回成全部入口
	r = h.api("DELETE", fmt.Sprintf("/api/v1/nodes/la-01/entries/%d", b), map[string]any{"dry_run": true})
	expect(t, r, 200)
	if !strings.Contains(r.raw2(), "只选了这个入口") || r.str("impact.users") != "4" {
		t.Fatalf("entry delete dry run: %s", r.raw)
	}
	approveChange(t, h, r.str("change_id")) // 删除入口是敏感操作
	sub = env.sub(relayTok, "clash-verge/v1.7")
	if strings.Contains(sub, "example.com") {
		t.Fatalf("relay plan must not see the node once its selection is empty:\n%s", sub)
	}
	if !strings.Contains(env.sub(env.subTokens[0], "clash-verge/v1.7"), "a.example.com") {
		t.Fatal("premium unaffected")
	}
	var ids []int64
	if err := h.a.Store.Pool.QueryRow(ctx, `SELECT entry_ids FROM plan_nodes pn JOIN plans p ON p.id = pn.plan_id WHERE p.code = 'relay'`).Scan(&ids); err != nil {
		t.Fatal(err)
	}
	if ids == nil || len(ids) != 0 {
		t.Fatalf("selection must become empty, not NULL: %v", ids)
	}
	// 节点不再给中转套餐的用户下发凭证
	users, err := h.a.Store.AvailableUsersForNode(ctx, env.node.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range users {
		if x.ID == u.ID {
			t.Fatal("relay user must not be synced to the node")
		}
	}
}
