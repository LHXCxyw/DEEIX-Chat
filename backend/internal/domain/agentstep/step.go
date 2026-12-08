// Package agentstep 记录一次运行中已确认的步骤，供中断后人工续跑参考。
package agentstep

import (
	"errors"
	"strings"
	"time"
)

type Kind string

const (
	// KindCommandExport 表示命令执行并提交了显式导出的产物。
	KindCommandExport Kind = "command_export"
	// KindBrowserVerify 表示项目浏览器完成一次验证。
	KindBrowserVerify Kind = "browser_verify"
	// KindArtifactPublish 表示产物的单个文件已写回工作区。
	KindArtifactPublish Kind = "artifact_publish"
)

const StatusConfirmed = "confirmed"

var ErrInvalid = errors.New("步骤记录无效")

type Step struct {
	OwnerUserID       uint
	ConversationID    uint
	MessageID         uint
	RunID             string
	Sequence          int
	Kind              Kind
	Status            string
	Summary           string
	ArtifactPublicID  string
	InputManifestHash string
	WorkspaceVersion  string
	CreatedAt         time.Time
}

func (s Step) Validate() error {
	if s.OwnerUserID == 0 || s.ConversationID == 0 || strings.TrimSpace(s.RunID) == "" || len(s.RunID) > 64 {
		return ErrInvalid
	}
	switch s.Kind {
	case KindCommandExport, KindBrowserVerify, KindArtifactPublish:
	default:
		return ErrInvalid
	}
	if len(s.ArtifactPublicID) > 32 || len(s.InputManifestHash) > 64 || len(s.WorkspaceVersion) > 64 || len(s.Summary) > 8192 {
		return ErrInvalid
	}
	return nil
}
