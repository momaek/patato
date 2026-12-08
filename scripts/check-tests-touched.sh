#!/bin/sh
# 改了服务端、CLI 或节点端的 Go 代码，就要同时改测试。
# 对 Agent 的消融实验里，18 次实现有 14 次只改实现、不补测试，现有检查全部通过。
#
# 用法：scripts/check-tests-touched.sh [基准提交]（默认 origin/main）
# 确实不需要测试时（纯重命名、注释、生成代码以外的机械改动），在任意一个提交信息里写一行
#   No-Test: <原因>
set -eu

base=${1:-origin/main}
mb=$(git merge-base "$base" HEAD)

changed=$(git diff --name-only "$mb" HEAD -- '*.go')
impl=$(printf '%s\n' "$changed" | grep -E '^(server|cli|node|nodeapi)/' | grep -v '_test\.go$' | grep -v '^server/internal/store/db/' || true)
tests=$(printf '%s\n' "$changed" | grep '_test\.go$' || true)

if [ -z "$impl" ] || [ -n "$tests" ]; then
	exit 0
fi
if git log --format=%B "$mb..HEAD" | grep -q '^No-Test: .\+'; then
	exit 0
fi

echo "改了这些 Go 实现文件，但没有改任何 *_test.go：" >&2
printf '%s\n' "$impl" | sed 's/^/  /' >&2
echo "补上覆盖这次行为变化的测试；确实不需要时在提交信息里写 No-Test: <原因>。" >&2
exit 1
