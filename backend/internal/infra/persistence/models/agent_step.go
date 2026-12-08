package models

// AgentRunStep 记录运行中已确认的步骤；sequence 在运行内单调递增。
type AgentRunStep struct {
	ControlPlaneModel
	OwnerUserID       uint   `gorm:"not null;index:idx_agent_run_steps_owner_conversation,priority:1;comment:归属用户ID"`
	ConversationID    uint   `gorm:"not null;index:idx_agent_run_steps_owner_conversation,priority:2;comment:会话ID"`
	MessageID         uint   `gorm:"not null;default:0;comment:助手消息ID"`
	RunID             string `gorm:"size:64;not null;index:idx_agent_run_steps_run;uniqueIndex:idx_agent_run_steps_run_sequence,priority:1;comment:运行ID"`
	Sequence          int    `gorm:"not null;uniqueIndex:idx_agent_run_steps_run_sequence,priority:2;comment:运行内序号"`
	Kind              string `gorm:"size:32;not null;comment:步骤类型"`
	Status            string `gorm:"size:16;not null;comment:步骤状态"`
	Summary           string `gorm:"type:text;not null;default:'';comment:步骤摘要JSON"`
	ArtifactPublicID  string `gorm:"size:32;not null;default:'';comment:关联产物ID"`
	InputManifestHash string `gorm:"size:64;not null;default:'';comment:输入清单哈希"`
	WorkspaceVersion  string `gorm:"size:64;not null;default:'';comment:工作区版本哈希"`
}

func (AgentRunStep) TableName() string { return "chat_agent_run_steps" }
