//go:build !nos3

package objectstorage

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestS3ObjectKeyAppliesPrefix(t *testing.T) {
	store := &S3Store{prefix: normalizeKey("/deeix-chat/prod/")}

	if got := store.objectKey("/user_1/2026/05/file.txt"); got != "deeix-chat/prod/user_1/2026/05/file.txt" {
		t.Fatalf("unexpected object key: %q", got)
	}
}

func TestS3ObjectKeyWithoutPrefix(t *testing.T) {
	store := &S3Store{}

	if got := store.objectKey("/user_1/2026/05/file.txt"); got != "user_1/2026/05/file.txt" {
		t.Fatalf("unexpected object key: %q", got)
	}
}

func TestS3PresignUsesPublicBaseURL(t *testing.T) {
	store, err := NewS3(context.Background(), S3Config{
		Endpoint:        "http://minio.internal:9000",
		PublicBaseURL:   "https://cdn.example.com",
		Region:          "auto",
		Bucket:          "deeix",
		Prefix:          "assets",
		AccessKeyID:     "key",
		SecretAccessKey: "secret",
		ForcePathStyle:  true,
	})
	if err != nil {
		t.Fatalf("NewS3() error = %v", err)
	}

	url, err := store.PresignGet(context.Background(), "user_1/2026/11/file_1_image.png", time.Hour)
	if err != nil {
		t.Fatalf("PresignGet() error = %v", err)
	}
	if !strings.HasPrefix(url, "https://cdn.example.com/deeix/assets/user_1/2026/11/file_1_image.png") {
		t.Fatalf("unexpected presigned url: %q", url)
	}
	if !strings.Contains(url, "X-Amz-Signature=") {
		t.Fatalf("presigned url missing signature: %q", url)
	}
}

func TestS3PresignRejectsInvalidInput(t *testing.T) {
	store, err := NewS3(context.Background(), S3Config{
		Endpoint: "https://cdn.example.com", Region: "auto", Bucket: "deeix",
		AccessKeyID: "key", SecretAccessKey: "secret", ForcePathStyle: true,
	})
	if err != nil {
		t.Fatalf("NewS3() error = %v", err)
	}

	if _, err = store.PresignGet(context.Background(), "  ", time.Hour); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("PresignGet() error = %v, want ErrInvalidKey", err)
	}
	if _, err = store.PresignGet(context.Background(), "user_1/file.png", 0); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("PresignGet() error = %v, want ErrInvalidKey", err)
	}
}

func TestLocalStorePresignUnsupported(t *testing.T) {
	store := NewLocal(t.TempDir())

	if _, err := store.PresignGet(context.Background(), "user_1/file.png", time.Hour); !errors.Is(err, ErrPresignUnsupported) {
		t.Fatalf("PresignGet() error = %v, want ErrPresignUnsupported", err)
	}
}
