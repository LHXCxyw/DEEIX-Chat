package objectstorage

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/config"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/objectstorage"
)

func TestFallbackStoreReadsFromHistoricalBackend(t *testing.T) {
	oldRoot := t.TempDir()
	newRoot := t.TempDir()
	oldStore := objectstorage.NewLocal(oldRoot)
	newStore := objectstorage.NewLocal(newRoot)

	if _, err := oldStore.Put(t.Context(), "user_1/2026/11/legacy.png", strings.NewReader("legacy"), objectstorage.PutOptions{SizeBytes: 6}); err != nil {
		t.Fatalf("seed legacy object: %v", err)
	}

	store := NewFallbackStore(newStore, []objectstorage.Store{oldStore})
	reader, _, err := store.Open(t.Context(), "user_1/2026/11/legacy.png")
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer reader.Close() //nolint:errcheck
	body, err := io.ReadAll(reader)
	if err != nil || string(body) != "legacy" {
		t.Fatalf("Open() body = %q, err = %v", body, err)
	}
}

func TestFallbackStoreWritesOnlyToPrimary(t *testing.T) {
	oldRoot := t.TempDir()
	newRoot := t.TempDir()
	oldStore := objectstorage.NewLocal(oldRoot)
	newStore := objectstorage.NewLocal(newRoot)
	store := NewFallbackStore(newStore, []objectstorage.Store{oldStore})

	if _, err := store.Put(t.Context(), "user_1/2026/11/fresh.png", strings.NewReader("fresh"), objectstorage.PutOptions{SizeBytes: 5}); err != nil {
		t.Fatalf("Put() error = %v", err)
	}
	if _, _, err := oldStore.Open(t.Context(), "user_1/2026/11/fresh.png"); !errors.Is(err, objectstorage.ErrNotFound) {
		t.Fatalf("primary write must not reach fallback, err = %v", err)
	}
}

func TestFallbackStoreDeleteCoversAllBackends(t *testing.T) {
	oldStore := objectstorage.NewLocal(t.TempDir())
	newStore := objectstorage.NewLocal(t.TempDir())
	key := "user_1/2026/11/both.png"
	for _, store := range []objectstorage.Store{oldStore, newStore} {
		if _, err := store.Put(t.Context(), key, strings.NewReader("x"), objectstorage.PutOptions{SizeBytes: 1}); err != nil {
			t.Fatalf("seed object: %v", err)
		}
	}

	if err := NewFallbackStore(newStore, []objectstorage.Store{oldStore}).Delete(t.Context(), key); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	for _, store := range []objectstorage.Store{oldStore, newStore} {
		if _, _, err := store.Open(t.Context(), key); !errors.Is(err, objectstorage.ErrNotFound) {
			t.Fatalf("object still present after delete, err = %v", err)
		}
	}
}

func TestFallbackStoreMissingObjectReturnsNotFound(t *testing.T) {
	store := NewFallbackStore(objectstorage.NewLocal(t.TempDir()), []objectstorage.Store{objectstorage.NewLocal(t.TempDir())})

	if _, _, err := store.Open(t.Context(), "user_1/missing.png"); !errors.Is(err, objectstorage.ErrNotFound) {
		t.Fatalf("Open() error = %v, want ErrNotFound", err)
	}
}

func TestFallbackStorePresignDelegatesToPrimary(t *testing.T) {
	store := NewFallbackStore(objectstorage.NewLocal(t.TempDir()), []objectstorage.Store{objectstorage.NewLocal(t.TempDir())})

	if _, err := store.PresignGet(t.Context(), "user_1/a.png", time.Hour); !errors.Is(err, objectstorage.ErrPresignUnsupported) {
		t.Fatalf("PresignGet() error = %v, want ErrPresignUnsupported", err)
	}
}

func TestRuntimeProviderFallsBackToLocalWhenS3BecomesPrimary(t *testing.T) {
	localRoot := t.TempDir()
	localStore := objectstorage.NewLocal(localRoot)
	if _, err := localStore.Put(t.Context(), "user_1/legacy.png", strings.NewReader("legacy"), objectstorage.PutOptions{SizeBytes: 6}); err != nil {
		t.Fatalf("seed legacy object: %v", err)
	}

	runtime := config.NewRuntime(config.Config{
		StorageBackend:    objectstorage.BackendS3,
		StorageS3Endpoint: "https://cdn.example.com",
		StorageS3Bucket:   "deeix",
		StorageS3Region:   "auto",
		StorageRootDir:    localRoot,
	})
	provider := NewRuntimeProvider(runtime, func(_ context.Context, cfg config.Config) (objectstorage.Store, error) {
		if cfg.StorageBackend == objectstorage.BackendS3 {
			return stubPresignStore{}, nil
		}
		return objectstorage.NewLocal(cfg.StorageRootDir), nil
	})

	store, err := provider.Open(t.Context())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	reader, _, err := store.Open(t.Context(), "user_1/legacy.png")
	if err != nil {
		t.Fatalf("Open() legacy error = %v", err)
	}
	defer reader.Close() //nolint:errcheck
	body, _ := io.ReadAll(reader)
	if string(body) != "legacy" {
		t.Fatalf("legacy body = %q", body)
	}
}

// stubPresignStore 模拟切换后的 S3 主存储：除预签名外不持有任何对象。
type stubPresignStore struct{}

func (stubPresignStore) Put(context.Context, string, io.Reader, objectstorage.PutOptions) (objectstorage.ObjectInfo, error) {
	return objectstorage.ObjectInfo{}, nil
}

func (stubPresignStore) Open(context.Context, string) (io.ReadCloser, objectstorage.ObjectInfo, error) {
	return nil, objectstorage.ObjectInfo{}, objectstorage.ErrNotFound
}

func (stubPresignStore) Delete(context.Context, string) error { return nil }

func (stubPresignStore) Materialize(context.Context, string) (string, func(), error) {
	return "", nil, objectstorage.ErrNotFound
}

func (stubPresignStore) PresignGet(context.Context, string, time.Duration) (string, error) {
	return "https://cdn.example.com/signed", nil
}
