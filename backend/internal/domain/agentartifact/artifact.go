// Package agentartifact 定义 Agent 执行产物的版本与输入清单契约。
// 产物一经提交即不可变；未提交的草稿不属于可用产物。
package agentartifact

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	// MaxFiles 是单个产物的文件数上限。
	MaxFiles = 128
	// MaxManifestFiles 是输入清单允许的文件数上限，与命令快照规模一致。
	MaxManifestFiles = 512
	// MaxFileBytes 是产物内单文件大小上限。
	MaxFileBytes = 8 << 20
	// MaxTotalBytes 是产物总字节上限。
	MaxTotalBytes = 64 << 20
	// MaxPathLength 与工作区路径上限保持一致。
	MaxPathLength = 1024
)

type Status string

const (
	// Staging 表示内容仍在写入，对后续步骤不可见。
	Staging Status = "staging"
	// Committed 表示全部文件已校验，产物不可变。
	Committed Status = "committed"
)

type Kind string

const (
	// KindCommandExport 表示断网命令容器显式导出的构建或报告产物。
	KindCommandExport Kind = "command_export"
)

var (
	ErrInvalid  = errors.New("产物参数无效")
	ErrNotFound = errors.New("产物不存在")
	ErrConflict = errors.New("产物状态冲突")
)

// ManifestFile 描述委托执行时使用的输入文件版本，用于把产物绑定到确定的输入。
type ManifestFile struct {
	Path    string
	Version int
	SHA256  string
}

// ManifestHash 对输入清单做规范化排序后求哈希。
// 重复路径、非法路径或非法摘要一律拒绝，避免同一份清单产生多种解释。
func ManifestHash(files []ManifestFile) (string, error) {
	if len(files) == 0 || len(files) > MaxManifestFiles {
		return "", ErrInvalid
	}
	sorted := make([]ManifestFile, len(files))
	copy(sorted, files)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Path < sorted[j].Path })
	var builder strings.Builder
	for i, item := range sorted {
		if _, err := NormalizePath(item.Path); err != nil {
			return "", ErrInvalid
		}
		if i > 0 && sorted[i-1].Path == item.Path {
			return "", ErrInvalid
		}
		if item.Version < 1 || !validSHA256(item.SHA256) {
			return "", ErrInvalid
		}
		builder.WriteString(item.Path)
		builder.WriteByte(0)
		builder.WriteString(strconv.Itoa(item.Version))
		builder.WriteByte(0)
		builder.WriteString(item.SHA256)
		builder.WriteByte('\n')
	}
	sum := sha256.Sum256([]byte(builder.String()))
	return hex.EncodeToString(sum[:]), nil
}

// File 是产物内的一个文件。StorageKey 由服务端写入，调用方不能指定。
type File struct {
	RelativePath string
	SizeBytes    int64
	SHA256       string
	MimeType     string
	StorageKey   string
}

func (f File) Validate() error {
	if _, err := NormalizePath(f.RelativePath); err != nil {
		return err
	}
	if f.SizeBytes < 0 || f.SizeBytes > MaxFileBytes || !validSHA256(f.SHA256) || strings.TrimSpace(f.StorageKey) == "" || len(f.StorageKey) > 1536 {
		return ErrInvalid
	}
	return nil
}

// Artifact 是一次执行导出的固定版本集合。
type Artifact struct {
	PublicID          string
	OwnerUserID       uint
	WorkspaceID       uint
	SourceRunID       string
	OperationID       string
	Kind              Kind
	InputManifestHash string
	ImageRef          string
	Status            Status
	FileCount         int
	TotalBytes        int64
	CreatedAt         time.Time
	UpdatedAt         time.Time
	Files             []File
}

// ValidateDraft 校验创建草稿所需的最小字段。
func (a Artifact) ValidateDraft() error {
	if a.OwnerUserID == 0 || a.WorkspaceID == 0 {
		return ErrInvalid
	}
	if strings.TrimSpace(a.PublicID) == "" || len(a.PublicID) > 32 {
		return ErrInvalid
	}
	if strings.TrimSpace(a.SourceRunID) == "" || len(a.SourceRunID) > 64 {
		return ErrInvalid
	}
	if strings.TrimSpace(a.OperationID) == "" || len(a.OperationID) > 128 {
		return ErrInvalid
	}
	if a.Kind != KindCommandExport {
		return ErrInvalid
	}
	if !validSHA256(a.InputManifestHash) || len(a.ImageRef) > 256 {
		return ErrInvalid
	}
	return nil
}

// ValidateCommit 校验待提交文件的路径唯一性、单文件与总量限制。
func ValidateCommit(files []File) (int64, error) {
	if len(files) == 0 || len(files) > MaxFiles {
		return 0, ErrInvalid
	}
	seen := make(map[string]bool, len(files))
	var total int64
	for _, file := range files {
		if err := file.Validate(); err != nil {
			return 0, err
		}
		if seen[file.RelativePath] {
			return 0, ErrInvalid
		}
		seen[file.RelativePath] = true
		total += file.SizeBytes
		if total > MaxTotalBytes {
			return 0, ErrInvalid
		}
	}
	return total, nil
}

// NormalizePath 只接受规范化 POSIX 相对路径。
func NormalizePath(name string) (string, error) {
	if name == "" || len(name) > MaxPathLength || strings.HasPrefix(name, "/") {
		return "", ErrInvalid
	}
	for _, r := range name {
		if r == '\\' || r == ':' || r == 0 || unicode.IsControl(r) {
			return "", ErrInvalid
		}
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." || part == ".." {
			return "", ErrInvalid
		}
	}
	return name, nil
}

func validSHA256(value string) bool {
	if len(value) != sha256.Size*2 || value != strings.ToLower(value) {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}
