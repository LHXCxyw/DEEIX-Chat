package models

// AgentArtifact 是执行器显式导出的固定版本产物；仅 committed 状态对用户与后续步骤可见。
type AgentArtifact struct {
	ControlPlaneModel
	PublicID          string `gorm:"size:32;not null;uniqueIndex:idx_agent_artifacts_public_id;comment:公开产物ID"`
	OwnerUserID       uint   `gorm:"not null;index:idx_agent_artifacts_owner;comment:归属用户ID"`
	WorkspaceID       uint   `gorm:"not null;index:idx_agent_artifacts_workspace;comment:来源工作区ID"`
	SourceRunID       string `gorm:"size:64;not null;index;comment:来源运行ID"`
	OperationID       string `gorm:"size:128;not null;index;comment:来源操作ID"`
	Kind              string `gorm:"size:32;not null;comment:产物类型"`
	InputManifestHash string `gorm:"size:64;not null;comment:输入版本清单哈希"`
	ImageRef          string `gorm:"size:256;not null;default:'';comment:执行镜像身份"`
	Status            string `gorm:"size:16;not null;index:idx_agent_artifacts_status;comment:状态(staging/committed)"`
	FileCount         int    `gorm:"not null;default:0;comment:文件数"`
	TotalBytes        int64  `gorm:"not null;default:0;comment:总字节数"`
}

func (AgentArtifact) TableName() string { return "chat_agent_artifacts" }

// AgentArtifactFile 记录产物内文件的对象存储位置与校验值，随产物提交才可见。
type AgentArtifactFile struct {
	ControlPlaneModel
	ArtifactID   uint   `gorm:"not null;uniqueIndex:idx_agent_artifact_files_path,priority:1;comment:产物ID"`
	RelativePath string `gorm:"size:1024;not null;uniqueIndex:idx_agent_artifact_files_path,priority:2;comment:规范化POSIX相对路径"`
	SizeBytes    int64  `gorm:"not null;default:0;comment:文件大小"`
	SHA256       string `gorm:"size:64;not null;comment:内容SHA256"`
	MimeType     string `gorm:"size:128;not null;default:'';comment:MIME类型"`
	StorageKey   string `gorm:"size:1536;not null;comment:对象存储键"`
}

func (AgentArtifactFile) TableName() string { return "chat_agent_artifact_files" }
