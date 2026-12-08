package main

import (
	"bytes"
	"errors"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestSkillCommandsExist 保证服务端下发给 Agent 的 skill.md 里写的每条 patato 命令和 flag 都真实存在：
// CLI 改名或删 flag 时这里先失败，而不是让 Agent 照着过时的说明书出错。
func TestSkillCommandsExist(t *testing.T) {
	raw, err := os.ReadFile("../../../server/internal/api/skill.md")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATATO_CONFIG", filepath.Join(t.TempDir(), "config.yaml"))
	// 没有 flag 的命令会真的发请求：一律回不可重试的 404，不等重试
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(404)
		w.Write([]byte(`{"error":{"code":"not_found","message":"x","retryable":false}}`))
	}))
	defer srv.Close()
	t.Setenv("PATATO_URL", srv.URL)
	t.Setenv("PATATO_TOKEN", "x")

	cmds := regexp.MustCompile("`patato ([^`]+)`").FindAllStringSubmatch(string(raw), -1)
	if len(cmds) < 10 {
		t.Fatalf("found only %d patato commands in skill.md", len(cmds))
	}
	for _, m := range cmds {
		words := strings.Fields(m[1])
		var path, flags []string
		for _, w := range words {
			switch {
			case strings.HasPrefix(w, "--"):
				flags = append(flags, strings.SplitN(strings.TrimPrefix(w, "--"), "=", 2)[0])
			case len(flags) == 0 && regexp.MustCompile(`^[a-z][a-z-]*$`).MatchString(w):
				path = append(path, w)
			}
		}
		// 命令路径到第一个占位参数为止：`node show <节点>` → node show
		if len(path) > 3 {
			path = path[:3]
		}
		help, err := helpOf(path)
		if err != nil {
			t.Errorf("skill.md `patato %s`: %v", m[1], err)
			continue
		}
		for _, f := range flags {
			if !strings.Contains(help, "--"+f+" ") && !strings.Contains(help, "--"+f+"\n") {
				t.Errorf("skill.md `patato %s`: flag --%s not accepted by `patato %s`", m[1], f, strings.Join(path, " "))
			}
		}
	}
}

// helpOf 找到最长的、能给出 -h 的命令前缀，返回它的帮助文本。没有 flag 的命令（如 plan list）
// 不解析 -h、直接发请求：只要错误不是「未知命令」就算存在，帮助文本为空。
func helpOf(path []string) (string, error) {
	for n := len(path); n >= 2; n-- {
		var out bytes.Buffer
		stdout := os.Stdout
		r, w, _ := os.Pipe()
		os.Stdout = w
		err := run(append(append([]string{}, path[:n]...), "-h"), &out)
		w.Close()
		os.Stdout = stdout
		var buf bytes.Buffer
		buf.ReadFrom(r)
		if errors.Is(err, flag.ErrHelp) {
			return buf.String(), nil
		}
		if n == len(path) && err != nil && !errors.Is(err, errUsage) && !strings.Contains(err.Error(), "未知命令") {
			return "", nil
		}
	}
	return "", errors.New("no such command")
}
