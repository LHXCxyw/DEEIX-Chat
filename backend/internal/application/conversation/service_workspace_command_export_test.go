package conversation

import (
	"context"
	"errors"
	"strings"
	"testing"

	runtime "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/agentruntime"
)

func TestNormalizeExportPlan(t *testing.T) {
	if plan, err := normalizeExportPlan(nil); err != nil || plan != nil {
		t.Fatalf("空声明应返回空计划：%v %v", plan, err)
	}
	plan, err := normalizeExportPlan([]string{"report.json", "dist"})
	if err != nil || len(plan) != 2 || plan[0] != "dist" || plan[1] != "report.json" {
		t.Fatalf("合法声明未规范化排序：%v %v", plan, err)
	}
	invalid := [][]string{
		{"/etc/passwd"},
		{"../escape"},
		{"a/../b"},
		{`a\b`},
		{"a:b"},
		{"a//b"},
		{"dist", "dist"},
		{"dist", "dist/app.js"},
	}
	for _, paths := range invalid {
		if _, err := normalizeExportPlan(paths); err == nil {
			t.Fatalf("非法导出声明未被拒绝：%v", paths)
		}
	}
	tooMany := make([]string, runtime.MaxExportPaths+1)
	for i := range tooMany {
		tooMany[i] = string(rune('a'+i%26)) + "-" + strings.Repeat("x", i%3)
	}
	if _, err := normalizeExportPlan(tooMany); err == nil {
		t.Fatal("超数量导出声明未被拒绝")
	}
}

func TestVerifyCommandExports(t *testing.T) {
	content := []byte("console.log(1)")
	digest := commandHash(content)
	manifest := []commandExportFile{{Path: "dist/app.js", SizeBytes: int64(len(content)), SHA256: digest}}
	collected := []runtime.ExportedFile{{Path: "dist/app.js", SizeBytes: int64(len(content)), SHA256: digest, Content: content}}
	files, err := verifyCommandExports(manifest, collected)
	if err != nil || len(files) != 1 || files[0].RelativePath != "dist/app.js" || string(files[0].Content) != string(content) {
		t.Fatalf("合法清单未通过：%+v %v", files, err)
	}
	cases := []struct {
		manifest  []commandExportFile
		collected []runtime.ExportedFile
	}{
		{nil, collected},
		{manifest, nil},
		{manifest, []runtime.ExportedFile{{Path: "dist/app.js", SizeBytes: int64(len(content)) + 1, SHA256: digest, Content: content}}},
		{manifest, []runtime.ExportedFile{{Path: "dist/app.js", SizeBytes: int64(len(content)), SHA256: strings.Repeat("0", 64), Content: content}}},
		{manifest, []runtime.ExportedFile{{Path: "other.js", SizeBytes: int64(len(content)), SHA256: digest, Content: content}}},
		{manifest, []runtime.ExportedFile{{Path: "dist/app.js", SizeBytes: int64(len(content)), SHA256: digest}}},
	}
	for _, item := range cases {
		if _, err := verifyCommandExports(item.manifest, item.collected); err == nil {
			t.Fatalf("不匹配清单未被拒绝：%+v", item)
		}
	}
}

func TestCommitCommandExportsSkipsUnsafeResults(t *testing.T) {
	service := &Service{}
	input := ExecuteToolInput{UserID: 1, RunID: "run", ToolCallID: "call"}
	collected := []runtime.ExportedFile{{Path: "dist/app.js", SizeBytes: 1, SHA256: commandHash([]byte("x")), Content: []byte("x")}}
	manifest := []commandExportFile{{Path: "dist/app.js", SizeBytes: 1, SHA256: commandHash([]byte("x"))}}
	cases := []struct {
		parsed commandRunnerResult
		exec   error
		want   string
	}{
		{parsed: commandRunnerResult{ExitCode: 1, Exports: manifest}, want: "skipped"},
		{parsed: commandRunnerResult{ExitCode: 0, Timeout: true, Exports: manifest}, want: "skipped"},
		{parsed: commandRunnerResult{ExitCode: 0, OutputLimit: true, Exports: manifest}, want: "skipped"},
		{parsed: commandRunnerResult{ExitCode: 0, ExportError: "导出路径复制失败", Exports: manifest}, want: "failed"},
		{parsed: commandRunnerResult{ExitCode: 0, Exports: manifest}, want: "failed"},
		{parsed: commandRunnerResult{ExitCode: 0, Exports: manifest}, exec: errors.New("boom"), want: "skipped"},
	}
	for _, item := range cases {
		got := service.commitCommandExports(context.Background(), input, "command-1", strings.Repeat("a", 64), 2, []string{"dist"}, item.parsed, runtime.Result{Exports: collected}, item.exec)
		if got["status"] != item.want {
			t.Fatalf("导出状态错误：%v（期望 %s）", got, item.want)
		}
	}
	if got := service.commitCommandExports(context.Background(), input, "command-1", strings.Repeat("a", 64), 2, nil, commandRunnerResult{}, runtime.Result{}, nil); got["status"] != "none" {
		t.Fatalf("未声明导出应返回 none：%v", got)
	}
}
