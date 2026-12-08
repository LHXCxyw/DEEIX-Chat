package conversation

import (
	"testing"

	model "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/conversation"
)

func TestArtifactPublishExpected(t *testing.T) {
	files := []model.ProjectFile{
		{PublicID: "file-a", RelativePath: "dist/app.js", Version: 3},
		{PublicID: "file-b", RelativePath: "README.md", Version: 1},
	}
	if version, id := artifactPublishExpected(files, "dist/app.js"); version != 3 || id != "file-a" {
		t.Fatalf("覆盖场景版本错误：%d %s", version, id)
	}
	if version, id := artifactPublishExpected(files, "dist/new.js"); version != 0 || id != "" {
		t.Fatalf("创建场景应返回 0：%d %s", version, id)
	}
	if version, id := artifactPublishExpected(nil, "dist/app.js"); version != 0 || id != "" {
		t.Fatalf("空工作区应返回 0：%d %s", version, id)
	}
}
