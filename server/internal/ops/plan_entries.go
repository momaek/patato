package ops

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/momaek/patato/server/internal/apierr"
	"github.com/momaek/patato/server/internal/change"
	"github.com/momaek/patato/server/internal/relay"
	"github.com/momaek/patato/server/internal/store"
	"github.com/momaek/patato/server/internal/store/db"
)

// 套餐下发节点的哪些入口（plan_nodes.entry_ids）：
//
//	NULL     全部入口，以后新加的也下发
//	非空数组  只下发这些入口；新加的入口不会自动出现
//	空数组    一个都不下发（选定的入口都被删除后出现），这个套餐的订阅里没有这个节点
//
// 只能通过删除入口变成空数组：选择时至少要选一个，不想下发就把节点从套餐卸载。

// entrySelection 是校验过的入口选择；all 为 true 表示全部入口。
type entrySelection struct {
	all     bool
	entries []db.NodeEntry
	node    db.Node
	routes  map[int64]db.Route
}

// resolveEntrySelection 校验入口 ID 属于这个节点，去重并按入口排序。
func resolveEntrySelection(ctx context.Context, q *db.Queries, n db.Node, ids []int64) (entrySelection, error) {
	sel := entrySelection{node: n}
	if len(ids) == 0 {
		return sel, apierr.BadRequest("empty_entry_selection", "至少选一个入口").
			WithHint("不传 entries 表示下发全部入口；不想让套餐看到这个节点，把节点从套餐卸载")
	}
	all, err := q.ListNodeEntries(ctx, n.ID)
	if err != nil {
		return sel, err
	}
	if len(all) == 0 {
		return sel, apierr.Conflict("node_has_no_entries", "节点 %s 还没有登记入口，只能下发全部（节点自己的地址）", n.Name).
			WithHint("不传 entries；或者先用 patato node entry add 给节点加入口")
	}
	want := map[int64]bool{}
	for _, id := range ids {
		want[id] = true
	}
	for _, e := range all {
		if want[e.ID] {
			sel.entries = append(sel.entries, e)
			delete(want, e.ID)
		}
	}
	if len(want) > 0 {
		missing := keys(want)
		strs := make([]string, len(missing))
		for i, id := range missing {
			strs[i] = strconv.FormatInt(id, 10)
		}
		return sel, apierr.NotFound("entry_not_found", "节点 %s 没有入口 %s", n.Code, strings.Join(strs, "、")).
			WithHint("用 GET /api/v1/nodes/%s/entries 查看入口 ID", n.Code)
	}
	if sel.routes, err = routesByID(ctx, q); err != nil {
		return sel, err
	}
	return sel, nil
}

func allEntries(n db.Node) entrySelection { return entrySelection{all: true, node: n} }

// selectionOf 把 plan_nodes.entry_ids 还原成选择，用于展示当前状态。已删除的入口不会留在数组里。
func selectionOf(ctx context.Context, q *db.Queries, n db.Node, ids []int64) (entrySelection, error) {
	if ids == nil {
		return allEntries(n), nil
	}
	sel := entrySelection{node: n}
	all, err := q.ListNodeEntries(ctx, n.ID)
	if err != nil {
		return sel, err
	}
	for _, e := range all {
		if slices.Contains(ids, e.ID) {
			sel.entries = append(sel.entries, e)
		}
	}
	sel.routes, err = routesByID(ctx, q)
	return sel, err
}

func routesByID(ctx context.Context, q *db.Queries) (map[int64]db.Route, error) {
	rs, err := q.ListRoutes(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]db.Route, len(rs))
	for _, r := range rs {
		out[r.ID] = r
	}
	return out, nil
}

// ids 是写进 plan_nodes.entry_ids 的值；全部入口为 nil（NULL）。
func (s entrySelection) ids() []int64 {
	if s.all {
		return nil
	}
	out := make([]int64, 0, len(s.entries))
	for _, e := range s.entries {
		out = append(out, e.ID)
	}
	return out
}

// names 给变更计划的 diff 用：全部入口为字符串「全部入口」，否则是入口名称列表。
func (s entrySelection) names() any {
	if s.all {
		return "全部入口"
	}
	out := make([]string, 0, len(s.entries))
	for _, e := range s.entries {
		out = append(out, fmt.Sprintf("%s（%d）", relay.EntryName(s.node, e, s.routes), e.ID))
	}
	return out
}

func (s entrySelection) describe() string {
	if s.all {
		return "全部入口（以后新加的入口也下发）"
	}
	if len(s.entries) == 0 {
		return "无（这个套餐的订阅里没有这个节点）"
	}
	names := s.names().([]string)
	return strings.Join(names, "、") + "（以后新加的入口不会自动下发）"
}

func planNames(ps []db.ListPlansWithEntrySelectionRow) string {
	names := make([]string, len(ps))
	for i, p := range ps {
		names[i] = "「" + p.Name + "」"
	}
	return "套餐" + strings.Join(names, "、")
}

func selectingNames(ps []db.ListPlansSelectingEntryRow) string {
	names := make([]string, len(ps))
	for i, p := range ps {
		names[i] = "「" + p.Name + "」"
	}
	return "套餐" + strings.Join(names, "、")
}

func (s entrySelection) equal(o entrySelection) bool {
	if s.all || o.all {
		return s.all == o.all
	}
	return slices.Equal(s.ids(), o.ids())
}

// ---- node.set_entries：修改套餐下发节点的哪些入口 ------------------------

type NodeSetEntries struct{ d *Deps }

func (*NodeSetEntries) Kind() string      { return "node.set_entries" }
func (*NodeSetEntries) Risk() change.Risk { return change.Normal }

type setEntriesParams struct {
	Node Ref `json:"node"`
	Plan Ref `json:"plan"`
	// Entries 为 null 或不传表示全部入口
	Entries *[]int64 `json:"entries"`
}

func (o *NodeSetEntries) Plan(ctx context.Context, q *db.Queries, raw json.RawMessage) (*change.Draft, error) {
	p, err := decode[setEntriesParams](raw)
	if err != nil {
		return nil, err
	}
	n, err := findNode(ctx, q, p.Node)
	if err != nil {
		return nil, err
	}
	pl, err := findPlan(ctx, q, p.Plan)
	if err != nil {
		return nil, err
	}
	cur, err := q.GetPlanNodeEntries(ctx, db.GetPlanNodeEntriesParams{PlanID: pl.ID, NodeID: n.ID})
	if store.IsNotFound(err) {
		return nil, apierr.Conflict("not_attached", "%s 没有挂在%s上", n.Name, pl.Name).
			WithHint("先用 POST /api/v1/nodes/%s:attach 挂到套餐，可以同时选入口", n.Code)
	}
	if err != nil {
		return nil, err
	}
	before, err := selectionOf(ctx, q, n, cur)
	if err != nil {
		return nil, err
	}
	after := allEntries(n)
	if p.Entries != nil {
		if after, err = resolveEntrySelection(ctx, q, n, *p.Entries); err != nil {
			return nil, err
		}
	}
	if before.equal(after) {
		return nil, apierr.Conflict("nothing_to_change", "%s 在%s里下发的入口没有变化", n.Name, pl.Name)
	}
	users, err := q.CountUsersInPlan(ctx, &pl.ID)
	if err != nil {
		return nil, err
	}
	steps := []string{
		fmt.Sprintf("%s 在%s里下发的入口：%s", n.Name, pl.Name, after.describe()),
		fmt.Sprintf("%d 名用户的订阅在下次更新时生效；去掉的入口在客户端刷新订阅前仍可连接", users),
	}
	return &change.Draft{
		Summary: fmt.Sprintf("修改%s下发的 %s 的入口", pl.Name, n.Name),
		Steps:   steps,
		Diff:    []change.DiffEntry{{Field: fmt.Sprintf("%s 下发的入口", pl.Name), Before: before.names(), After: after.names()}},
		Impact:  change.Impact{Users: users, Nodes: 1},
		Targets: []change.Target{nodeTarget(n), planTarget(pl)},
	}, nil
}

func (o *NodeSetEntries) Apply(ctx context.Context, q *db.Queries, raw json.RawMessage) (any, error) {
	p, err := decode[setEntriesParams](raw)
	if err != nil {
		return nil, err
	}
	n, err := findNode(ctx, q, p.Node)
	if err != nil {
		return nil, err
	}
	pl, err := findPlan(ctx, q, p.Plan)
	if err != nil {
		return nil, err
	}
	sel := allEntries(n)
	if p.Entries != nil {
		// 预演之后入口可能被删除：重新校验，不悄悄少下发
		if sel, err = resolveEntrySelection(ctx, q, n, *p.Entries); err != nil {
			return nil, err
		}
	}
	rows, err := q.SetPlanNodeEntries(ctx, db.SetPlanNodeEntriesParams{PlanID: pl.ID, NodeID: n.ID, EntryIds: sel.ids()})
	if err != nil {
		return nil, err
	}
	if rows == 0 {
		return nil, apierr.Conflict("not_attached", "%s 没有挂在%s上", n.Name, pl.Name)
	}
	if err := q.BumpPlanVersion(ctx, pl.ID); err != nil {
		return nil, err
	}
	if err := q.BumpNodeVersion(ctx, n.ID); err != nil {
		return nil, err
	}
	return map[string]any{"node": n.Code, "plan": pl.Code, "entries": sel.ids()}, nil
}
