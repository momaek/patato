-- +goose Up

-- entry_ids：这个套餐只下发节点的哪些入口（node_entries.id）。
--   NULL：全部入口，以后新加的入口也下发（原来的行为）；
--   非空数组：只下发这些入口；
--   空数组：一个都不下发（选定的入口都被删除后会出现），用户订阅里没有这个节点。
-- 这是订阅可见性，不是访问控制：同一节点的入口共用用户凭证，知道其他入口地址的用户仍能连接。
ALTER TABLE plan_nodes ADD COLUMN entry_ids bigint[];

-- +goose Down
ALTER TABLE plan_nodes DROP COLUMN entry_ids;
