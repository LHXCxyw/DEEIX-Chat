package objectstorage

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/objectstorage"
)

// FallbackStore 让切换存储后端后历史对象仍然可读：
// 写入只落主存储，读取按顺序回退到其他已配置的存储，删除覆盖全部。
// 这样本地与对象存储可以同时存在，不需要迁移即可兼容两种加载方式。
type FallbackStore struct {
	primary  objectstorage.Store
	fallback []objectstorage.Store
}

// NewFallbackStore 创建带回退链的存储；fallback 为空时等价于直接使用 primary。
func NewFallbackStore(primary objectstorage.Store, fallback []objectstorage.Store) objectstorage.Store {
	if len(fallback) == 0 {
		return primary
	}
	return &FallbackStore{primary: primary, fallback: fallback}
}

func (s *FallbackStore) Put(ctx context.Context, key string, body io.Reader, opts objectstorage.PutOptions) (objectstorage.ObjectInfo, error) {
	return s.primary.Put(ctx, key, body, opts)
}

// Open 依次尝试各存储；只在"对象不存在"时继续回退，其余错误立即返回，
// 避免把权限或网络故障伪装成对象缺失。
func (s *FallbackStore) Open(ctx context.Context, key string) (io.ReadCloser, objectstorage.ObjectInfo, error) {
	reader, info, err := s.primary.Open(ctx, key)
	if err == nil || !isMissingObject(err) {
		return reader, info, err
	}
	for _, store := range s.fallback {
		reader, info, fallbackErr := store.Open(ctx, key)
		if fallbackErr == nil {
			return reader, info, nil
		}
		if !isMissingObject(fallbackErr) {
			return nil, objectstorage.ObjectInfo{}, fallbackErr
		}
	}
	return nil, objectstorage.ObjectInfo{}, objectstorage.ErrNotFound
}

func (s *FallbackStore) Materialize(ctx context.Context, key string) (string, func(), error) {
	path, cleanup, err := s.primary.Materialize(ctx, key)
	if err == nil || !isMissingObject(err) {
		return path, cleanup, err
	}
	for _, store := range s.fallback {
		path, cleanup, fallbackErr := store.Materialize(ctx, key)
		if fallbackErr == nil {
			return path, cleanup, nil
		}
		if !isMissingObject(fallbackErr) {
			return "", nil, fallbackErr
		}
	}
	return "", nil, objectstorage.ErrNotFound
}

// Delete 覆盖全部存储：对象可能存在于切换前的后端，漏删会留下孤立数据。
func (s *FallbackStore) Delete(ctx context.Context, key string) error {
	err := s.primary.Delete(ctx, key)
	for _, store := range s.fallback {
		if storeErr := store.Delete(ctx, key); storeErr != nil && err == nil {
			err = storeErr
		}
	}
	return err
}

// PresignGet 只由主存储签发：直链地址绑定具体后端，回退签出的地址可能指向不存在或不可访问的对象。
func (s *FallbackStore) PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error) {
	return s.primary.PresignGet(ctx, key, ttl)
}

// StatPrimary 只查主存储：用于判断能否签发直链，回退后端的对象不能被签发。
func (s *FallbackStore) StatPrimary(ctx context.Context, key string) (objectstorage.ObjectInfo, error) {
	if statter, ok := s.primary.(primaryStatter); ok {
		return statter.StatPrimary(ctx, key)
	}
	return objectstorage.ObjectInfo{}, objectstorage.ErrPresignUnsupported
}

// primaryStatter 由支持直链的存储实现，用于确认对象确实落在当前可签发后端。
type primaryStatter interface {
	StatPrimary(ctx context.Context, key string) (objectstorage.ObjectInfo, error)
}

func isMissingObject(err error) bool {
	return errors.Is(err, objectstorage.ErrNotFound) || errors.Is(err, objectstorage.ErrInvalidKey)
}
