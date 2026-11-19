package skill

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"testing"
)

type archiveEntry struct {
	name, body string
	mode       fs.FileMode
}

func testZIP(t *testing.T, entries []archiveEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, entry := range entries {
		h := &zip.FileHeader{Name: entry.name, Method: zip.Deflate}
		h.SetMode(entry.mode | 0644)
		f, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(f, entry.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestParseImportZIP(t *testing.T) {
	md := "---\nname: pack\ndescription: test\n---\n# Instructions"
	entries := []archiveEntry{{"repo-sha/skills/p/SKILL.md", md, 0}, {"repo-sha/skills/p/scripts/run.txt", "data", 0}, {"repo-sha/README.md", "ignored", 0}, {"repo-sha/skills/other/SKILL.md", "other", 0}}
	input, files, err := parseImportZIP(context.Background(), testZIP(t, entries), "skills/p", true, githubImportLimits)
	if err != nil || input.Markdown != md || input.Title != "pack" || input.Description != "test" || len(files) != 1 || files[0].Path != "scripts/run.txt" || string(files[0].Content) != "data" {
		t.Fatalf("结果不符：%+v %+v %v", input, files, err)
	}
	if _, _, err := parseImportZIP(context.Background(), testZIP(t, entries), "", true, githubImportLimits); err == nil {
		t.Fatal("不应接受多个未指定的技能目录")
	}
}

func TestParseImportZIPAcceptsDirectoryEntriesWithoutSlash(t *testing.T) {
	// 部分 Windows 压缩工具只用 DOS 目录属性表示目录，条目名不带结尾斜杠
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, entry := range []struct {
		name string
		dir  bool
	}{{"wrapper", true}, {"wrapper/agents", true}, {"wrapper/agents/openai.yaml", false}, {"wrapper/SKILL.md", false}} {
		header := &zip.FileHeader{Name: entry.name, Method: zip.Store, CreatorVersion: 0}
		if entry.dir {
			header.ExternalAttrs = 0x10
		}
		file, err := w.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if !entry.dir {
			body := "---\nname: pack\ndescription: test\n---\n# body"
			if _, err := io.WriteString(file, body); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	input, files, err := parseImportZIP(context.Background(), buf.Bytes(), "wrapper", false, uploadImportLimits)
	if err != nil {
		t.Fatalf("目录条目无斜杠时应可导入：%v", err)
	}
	if input.Title != "pack" || len(files) != 1 || files[0].Path != "agents/openai.yaml" {
		t.Fatalf("导入结果不符：%+v %+v", input, files)
	}
}

func TestParseImportZIPNormalizesWindowsPathsAndManifestCase(t *testing.T) {
	entries := []archiveEntry{
		{`.\wrapper\Skill.md`, "---\nname: pack\ndescription: test\n---\n# body", 0},
		{`.\wrapper\agents\openai.yaml`, "openai: true", 0},
	}
	input, files, err := parseImportZIP(context.Background(), testZIP(t, entries), "wrapper", false, uploadImportLimits)
	if err != nil {
		t.Fatalf("反斜杠路径与小写清单名应可导入：%v", err)
	}
	if input.Title != "pack" || len(files) != 1 || files[0].Path != "agents/openai.yaml" {
		t.Fatalf("导入结果不符：%+v %+v", input, files)
	}
}

func TestParseImportZIPTruncatesOversizedMetadata(t *testing.T) {
	md := "---\nname: " + strings.Repeat("n", 80) + "\ndescription: " + strings.Repeat("d", 300) + "\n---\n# body"
	input, _, err := parseImportZIP(context.Background(), testZIP(t, []archiveEntry{{"pack/SKILL.md", md, 0}}), "pack", false, uploadImportLimits)
	if err != nil {
		t.Fatalf("超长元数据应截断而非拒绝：%v", err)
	}
	if len([]rune(input.Title)) != 64 || len([]rune(input.Description)) != 256 {
		t.Fatalf("元数据未按上限截断：title=%d description=%d", len([]rune(input.Title)), len([]rune(input.Description)))
	}
}

func TestParseImportZIPRejectsUnsafeEntries(t *testing.T) {
	for _, entry := range []archiveEntry{
		{"../outside", "x", 0}, {"/absolute", "x", 0}, {`C:\absolute`, "x", 0}, {"a//b", "x", 0},
		{"a/NUL.txt", "x", 0}, {"a/te\x00xt", "x", 0}, {"a/pipe", "x", fs.ModeNamedPipe},
		{"a/link", "target", fs.ModeSymlink}, {"a/link/", "", fs.ModeSymlink}, {"skill.md", "duplicate", 0},
		{"SKILL.md/x", "conflict", 0}, {"big", strings.Repeat("x", maxResourceBytes+1), 0},
	} {
		t.Run(entry.name, func(t *testing.T) {
			zipData := testZIP(t, []archiveEntry{{"SKILL.md", "# Skill", 0}, entry})
			if _, _, err := parseImportZIP(context.Background(), zipData, "", false, uploadImportLimits); err == nil {
				t.Fatal("接受了不安全条目")
			}
		})
	}
}

func TestParseImportZIPLimits(t *testing.T) {
	for _, tc := range []struct {
		name        string
		count, size int
		prefix      string
	}{
		{"资源数量", 65, 0, "pkg"}, {"资源总量", 5, 1 << 20, "pkg"},
		{"归档条目", 1000, 0, "elsewhere"}, {"解压总量", 5, 7 << 20, "elsewhere"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entries := []archiveEntry{{"pkg/SKILL.md", "# Skill", 0}}
			body := strings.Repeat("x", tc.size)
			for i := 0; i < tc.count; i++ {
				entries = append(entries, archiveEntry{fmt.Sprintf("%s/f%d", tc.prefix, i), body, 0})
			}
			if _, _, err := parseImportZIP(context.Background(), testZIP(t, entries), "pkg", false, uploadImportLimits); err == nil {
				t.Fatal("接受了超限归档")
			}
		})
	}
	if _, _, err := parseImportZIP(context.Background(), make([]byte, MaxImportZIPBytes+1), "", false, uploadImportLimits); err == nil {
		t.Fatal("接受了超限上传")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func githubTestClient(t *testing.T, sha, otherSHA string, ambiguous bool) *http.Client {
	t.Helper()
	const api = "https://api.github.com/repos/org/repo"
	refBody := func(ref, sha string) string {
		return fmt.Sprintf(`{"ref":%q,"object":{"type":"commit","sha":%q}}`, ref, sha)
	}
	treeBody := func() string {
		return `{"truncated":false,"tree":[` +
			`{"path":"pkg","type":"tree"},` +
			`{"path":"pkg/SKILL.md","type":"blob","size":5,"sha":"skillsha"},` +
			`{"path":"pkg/notes.txt","type":"blob","size":4,"sha":"notessha"},` +
			`{"path":"pkg/inner","type":"tree"},` +
			`{"path":"pkg/inner/SKILL.md","type":"blob","size":5,"sha":"innerskill"},` +
			`{"path":"pkg/inner/data.txt","type":"blob","size":4,"sha":"notessha"},` +
			`{"path":"other/SKILL.md","type":"blob","size":5,"sha":"otherskill"}]}`
	}
	return &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "" {
			t.Fatal("意外的认证头")
		}
		body, status := "", 200
		switch {
		case r.URL.String() == api:
			body = `{"private":false,"visibility":"public","default_branch":"main"}`
		case r.URL.String() == api+"/git/ref/heads/main":
			body = refBody("refs/heads/main", sha)
		case r.URL.String() == api+"/git/ref/heads/feature/one":
			body = refBody("refs/heads/feature/one", sha)
		case r.URL.String() == api+"/git/ref/tags/feature/one":
			if ambiguous {
				body = refBody("refs/tags/feature/one", otherSHA)
			} else {
				body = refBody("refs/tags/feature/one", sha)
			}
		case strings.HasPrefix(r.URL.String(), api+"/git/trees/"):
			body = treeBody()
		case r.URL.String() == api+"/git/blobs/skillsha" || r.URL.String() == api+"/git/blobs/innerskill" || r.URL.String() == api+"/git/blobs/otherskill":
			body = `{"encoding":"base64","content":"aGVsbG8="}`
		case r.URL.String() == api+"/git/blobs/notessha":
			body = `{"encoding":"base64","content":"bm90ZQ=="}`
		case strings.HasPrefix(r.URL.String(), "https://codeload.github.com/"):
			t.Fatal("不应下载仓库归档")
		default:
			if !strings.HasPrefix(r.URL.String(), api+"/git/ref/") {
				t.Fatalf("意外请求：%s", r.URL)
			}
			status = 404
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
}

func TestGitHubResolveTargetAndSelectiveDownload(t *testing.T) {
	sha := strings.Repeat("a", 40)
	otherSHA := strings.Repeat("b", 40)
	const root = "https://github.com/org/repo"
	client := githubTestClient(t, sha, otherSHA, false)
	for _, tc := range []struct {
		name, link, path string
		want             []string
	}{
		{"根仓库", root, "", []string{"other", "pkg", "pkg/inner"}},
		{"目录", root + "/tree/feature/one/pkg", "", []string{"pkg", "pkg/inner"}},
		{"文件", root + "/blob/feature/one/pkg/SKILL.md", "", []string{"pkg", "pkg/inner"}},
		{"显式目录", root, "pkg", []string{"pkg", "pkg/inner"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target, err := resolveGitHubTarget(context.Background(), client, tc.link, "", tc.path)
			if err != nil || target.sha != sha || target.repo != "org/repo" || fmt.Sprint(target.paths) != fmt.Sprint(tc.want) {
				t.Fatalf("解析结果不符：%+v %v", target, err)
			}
		})
	}
	// 分支与标签同名且指向不同提交时要求用户显式指定 ref
	ambiguous := githubTestClient(t, sha, otherSHA, true)
	if _, err := resolveGitHubTarget(context.Background(), ambiguous, root+"/tree/feature/one/pkg", "", ""); !errors.Is(err, ErrGitHubAmbiguous) {
		t.Fatalf("歧义未拒绝：%v", err)
	}

	// 只下载选中目录，合成 ZIP 后可被解析；嵌套技能目录不并入父技能
	archive, err := downloadGitHubSkillDirectory(context.Background(), client, "org/repo", sha, "pkg")
	if err != nil {
		t.Fatal(err)
	}
	input, files, err := parseImportZIP(context.Background(), archive, "pkg", false, uploadImportLimits)
	if err != nil || input.Markdown != "hello" || len(files) != 1 || files[0].Path != "notes.txt" || string(files[0].Content) != "note" {
		t.Fatalf("目录下载结果不符：%+v %+v %v", input, files, err)
	}
	for _, input := range []string{"http://github.com/org/repo", "https://evil.test/org/repo", "https://github.com:443/org/repo", "https://github.com/org/..", "https://github.com/org/repo/blob/main/README.md", "https://github.com@evil.test/org/repo"} {
		if _, err := parseGitHubLink(input); err == nil {
			t.Fatalf("接受了 %q", input)
		}
	}
}

func TestImportResourceTextClassification(t *testing.T) {
	entries := []archiveEntry{{"SKILL.md", "# Skill", 0}, {"text", "有效\t\r\n", 0}, {"control", "valid\u0085", 0}, {"contains-nul", "a\x00b", 0}, {"invalid", "\xff", 0}}
	_, files, err := parseImportZIP(context.Background(), testZIP(t, entries), ".", false, uploadImportLimits)
	if err != nil || len(files) != 4 {
		t.Fatalf("资源解析：%v", err)
	}
	for _, file := range files {
		if file.IsText != (file.Path == "text") {
			t.Fatalf("分类错误：%s", file.Path)
		}
	}
}
