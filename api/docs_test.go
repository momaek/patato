package api

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestDocLinks 保证仓库里的 Markdown 不指向不存在的文件：相对链接和反引号里写的仓库路径都要存在。
// 文档里能被代码说清的事实不该写成散文；剩下的散文至少不能指错地方。
func TestDocLinks(t *testing.T) {
	root := ".."
	var docs []string
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == ".git" || d.Name() == "dist" || strings.HasPrefix(d.Name(), ".amp")) {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(p, ".md") {
			docs = append(docs, p)
		}
		return nil
	})
	if len(docs) == 0 {
		t.Fatal("no markdown found")
	}
	link := regexp.MustCompile(`\]\(([^)\s#]+)(#[^)]*)?\)`)
	// 反引号里的仓库路径：以顶层目录开头、带斜杠或扩展名
	code := regexp.MustCompile("`((?:server|cli|node|nodeapi|api|web|deploy|scripts|docs)/[A-Za-z0-9_./-]+)`")
	for _, doc := range docs {
		b, err := os.ReadFile(doc)
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Dir(doc)
		for _, m := range link.FindAllStringSubmatch(string(b), -1) {
			target := m[1]
			if strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") {
				continue
			}
			if _, err := os.Stat(filepath.Join(dir, target)); err != nil {
				t.Errorf("%s: broken link %s", doc, target)
			}
		}
		for _, m := range code.FindAllStringSubmatch(string(b), -1) {
			p := strings.TrimSuffix(strings.TrimSuffix(m[1], "/..."), "/")
			// 构建产物（gitignore）在干净的检出里不存在
			if strings.ContainsAny(p, "*{}<>") || strings.HasSuffix(p, "/dist") || strings.Contains(p, "/dist/") || strings.Contains(p, "node_modules") {
				continue
			}
			if _, err := os.Stat(filepath.Join(root, p)); err != nil {
				t.Errorf("%s: path %s does not exist", doc, m[1])
			}
		}
	}
}
