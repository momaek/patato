# Patato

```bash
make lint && make test     # 集成测试要 PostgreSQL：PATATO_TEST_DATABASE_URL 或本机 Docker
make generate              # 改了 SQL 之后
cd web && pnpm gen:api && pnpm lint && pnpm typecheck
```

代码和测试是规格；CI 跑的检查都要过。
