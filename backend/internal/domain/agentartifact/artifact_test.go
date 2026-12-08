package agentartifact

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func validSHA(seed string) string {
	return sha256Hex([]byte(seed))
}

func TestNormalizePath(t *testing.T) {
	valid := []string{"report.json", "dist/index.html", "a/b/c.txt"}
	for _, name := range valid {
		if got, err := NormalizePath(name); err != nil || got != name {
			t.Fatalf("合法路径被拒绝：%q err=%v", name, err)
		}
	}
	invalid := []string{"", "/etc/passwd", "../x", "a/../b", "a//b", "a/./b", "a\\b", "a:b", "a/b/", "x\x00y"}
	for _, name := range invalid {
		if _, err := NormalizePath(name); err == nil {
			t.Fatalf("非法路径未被拒绝：%q", name)
		}
	}
}

func TestManifestHashIsStableAndOrderIndependent(t *testing.T) {
	first := []ManifestFile{
		{Path: "b.go", Version: 2, SHA256: validSHA("b")},
		{Path: "a.go", Version: 1, SHA256: validSHA("a")},
	}
	second := []ManifestFile{first[1], first[0]}
	left, err := ManifestHash(first)
	if err != nil {
		t.Fatal(err)
	}
	right, err := ManifestHash(second)
	if err != nil {
		t.Fatal(err)
	}
	if left != right || len(left) != 64 {
		t.Fatalf("清单哈希不稳定：%s %s", left, right)
	}
	if _, err := ManifestHash([]ManifestFile{first[0], first[0]}); err == nil {
		t.Fatal("重复路径未被拒绝")
	}
	if _, err := ManifestHash([]ManifestFile{{Path: "a.go", Version: 0, SHA256: validSHA("a")}}); err == nil {
		t.Fatal("非法版本未被拒绝")
	}
	if _, err := ManifestHash([]ManifestFile{{Path: "a.go", Version: 1, SHA256: strings.ToUpper(validSHA("a"))}}); err == nil {
		t.Fatal("大写摘要未被拒绝")
	}
	if _, err := ManifestHash(nil); err == nil {
		t.Fatal("空清单未被拒绝")
	}
}

func TestValidateCommitLimits(t *testing.T) {
	file := File{RelativePath: "dist/app.js", SizeBytes: 10, SHA256: validSHA("x"), StorageKey: "artifact/1/a/key.js"}
	if _, err := ValidateCommit([]File{file}); err != nil {
		t.Fatalf("合法文件被拒绝：%v", err)
	}
	if _, err := ValidateCommit(nil); err == nil {
		t.Fatal("空产物未被拒绝")
	}
	if _, err := ValidateCommit([]File{file, file}); err == nil {
		t.Fatal("重复路径未被拒绝")
	}
	total := make([]File, 0, MaxFiles+1)
	for i := 0; i <= MaxFiles; i++ {
		item := file
		item.RelativePath = "dist/" + string(rune('a'+i%26)) + string(rune('a'+i/26)) + ".js"
		total = append(total, item)
	}
	if _, err := ValidateCommit(total); err == nil {
		t.Fatal("超文件数未被拒绝")
	}
	big := File{RelativePath: "big.bin", SizeBytes: MaxFileBytes + 1, SHA256: validSHA("y"), StorageKey: "artifact/1/a/big"}
	if _, err := ValidateCommit([]File{big}); err == nil {
		t.Fatal("超单文件大小未被拒绝")
	}
}

func TestValidateDraft(t *testing.T) {
	base := Artifact{PublicID: "0123456789abcdef0123456789abcdef", OwnerUserID: 1, WorkspaceID: 2, SourceRunID: "run-1", OperationID: "command-1", Kind: KindCommandExport, InputManifestHash: validSHA("manifest")}
	if err := base.ValidateDraft(); err != nil {
		t.Fatalf("合法草稿被拒绝：%v", err)
	}
	broken := base
	broken.Kind = "unknown"
	if err := broken.ValidateDraft(); err == nil {
		t.Fatal("未知产物类型未被拒绝")
	}
	broken = base
	broken.InputManifestHash = "short"
	if err := broken.ValidateDraft(); err == nil {
		t.Fatal("非法清单哈希未被拒绝")
	}
	broken = base
	broken.SourceRunID = ""
	if err := broken.ValidateDraft(); err == nil {
		t.Fatal("缺少运行标识未被拒绝")
	}
}
