package conversation

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"sort"
	"testing"

	appartifact "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/agentartifact"
	domainartifact "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/agentartifact"
	runtime "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/agentruntime"
)

// fakeArtifactService 模拟已提交产物的读取能力。
type fakeArtifactService struct {
	artifact domainartifact.Artifact
	contents map[string][]byte
	hashes   map[string]string
}

func (f *fakeArtifactService) CreateCommitted(context.Context, appartifact.CommitInput) (*domainartifact.Artifact, error) {
	return nil, errors.New("not used")
}

func (f *fakeArtifactService) Get(_ context.Context, ownerUserID uint, publicID string) (*domainartifact.Artifact, error) {
	if ownerUserID != f.artifact.OwnerUserID || publicID != f.artifact.PublicID || f.artifact.Status != domainartifact.Committed {
		return nil, domainartifact.ErrNotFound
	}
	item := f.artifact
	return &item, nil
}

func (f *fakeArtifactService) Files(ctx context.Context, ownerUserID uint, publicID string) ([]domainartifact.File, error) {
	if _, err := f.Get(ctx, ownerUserID, publicID); err != nil {
		return nil, err
	}
	files := make([]domainartifact.File, 0, len(f.contents))
	for name, data := range f.contents {
		files = append(files, domainartifact.File{RelativePath: name, SizeBytes: int64(len(data)), SHA256: f.hashes[name], StorageKey: "artifact/" + name})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].RelativePath < files[j].RelativePath })
	return files, nil
}

func (f *fakeArtifactService) OpenFile(ctx context.Context, ownerUserID uint, publicID string, relativePath string) (io.ReadCloser, domainartifact.File, error) {
	if _, err := f.Get(ctx, ownerUserID, publicID); err != nil {
		return nil, domainartifact.File{}, err
	}
	data, ok := f.contents[relativePath]
	if !ok {
		return nil, domainartifact.File{}, domainartifact.ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(data)), domainartifact.File{RelativePath: relativePath, SizeBytes: int64(len(data)), SHA256: f.hashes[relativePath]}, nil
}

func newArtifactBrowserFixture(entry string) (*Service, ExecuteToolInput, browserArguments) {
	contents := map[string][]byte{
		"index.html": []byte("<!doctype html><html><body>artifact</body></html>"),
		"app.js":     []byte("console.log('artifact')"),
		"README.md":  []byte("# not a browser resource"),
	}
	hashes := make(map[string]string, len(contents))
	for name, data := range contents {
		hashes[name] = commandHash(data)
	}
	service := &Service{artifactSvc: &fakeArtifactService{
		artifact: domainartifact.Artifact{
			PublicID:    "0123456789abcdef0123456789abcdef",
			OwnerUserID: 1,
			WorkspaceID: 9,
			Status:      domainartifact.Committed,
		},
		contents: contents,
		hashes:   hashes,
	}}
	input := ExecuteToolInput{UserID: 1, RunID: "run-1", ToolCallID: "call-1"}
	args := browserArguments{Entry: entry, Actions: []browserAction{{Type: "screenshot"}}, ArtifactID: "0123456789abcdef0123456789abcdef"}
	return service, input, args
}

func TestArtifactBrowserSnapshotBindsArtifactContent(t *testing.T) {
	service, input, args := newArtifactBrowserFixture("index.html")
	snapshot, err := service.artifactBrowserSnapshot(context.Background(), input, args, 9)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.ArtifactPublicID != args.ArtifactID || len(snapshot.Files) != 2 {
		t.Fatalf("unexpected snapshot: %+v", snapshot)
	}
	if snapshot.Files[0].Path != "app.js" || snapshot.Files[1].Path != "index.html" {
		t.Fatalf("unexpected file order: %+v", snapshot.Files)
	}
	data, err := base64.StdEncoding.DecodeString(snapshot.Files[1].Data)
	if err != nil || string(data) != "<!doctype html><html><body>artifact</body></html>" {
		t.Fatalf("unexpected snapshot content: %q err=%v", data, err)
	}
	manifest := ""
	for _, file := range snapshot.Files {
		manifest += file.Path + "\x00" + file.SHA256 + "\n"
	}
	if snapshot.Hash != commandHash([]byte(manifest)) || snapshot.Hash == "" {
		t.Fatalf("snapshot hash not bound to artifact content")
	}
}

func TestArtifactBrowserSnapshotRejectsCrossWorkspace(t *testing.T) {
	service, input, args := newArtifactBrowserFixture("index.html")
	if _, err := service.artifactBrowserSnapshot(context.Background(), input, args, 10); !errors.Is(err, runtime.ErrDenied) {
		t.Fatalf("cross-workspace read not denied: %v", err)
	}
}

func TestArtifactBrowserSnapshotRejectsUncommittedOrMissingEntry(t *testing.T) {
	service, input, args := newArtifactBrowserFixture("index.html")
	service.artifactSvc.(*fakeArtifactService).artifact.Status = domainartifact.Staging
	if _, err := service.artifactBrowserSnapshot(context.Background(), input, args, 9); !errors.Is(err, ErrInvalidFileReference) {
		t.Fatalf("uncommitted artifact accepted: %v", err)
	}
	service, input, args = newArtifactBrowserFixture("missing.html")
	if _, err := service.artifactBrowserSnapshot(context.Background(), input, args, 9); !errors.Is(err, ErrInvalidFileReference) {
		t.Fatalf("missing entry accepted: %v", err)
	}
}

func TestArtifactBrowserSnapshotRejectsTamperedContent(t *testing.T) {
	service, input, args := newArtifactBrowserFixture("index.html")
	fake := service.artifactSvc.(*fakeArtifactService)
	fake.contents["index.html"] = []byte("tampered")
	if _, err := service.artifactBrowserSnapshot(context.Background(), input, args, 9); err == nil {
		t.Fatal("tampered artifact content accepted")
	}
}
