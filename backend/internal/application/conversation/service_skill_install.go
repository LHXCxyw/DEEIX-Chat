package conversation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/channel"
	appskill "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/skill"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/llm"
)

const (
	installSkillToolName = "install_skill_from_github"
	// 单轮安装次数上限：避免模型反复下载同一个仓库。
	maxSkillInstallsPerTurn = 3
)

// skillInstaller 由技能服务实现：只安装到当前用户的个人技能库。
type skillInstaller interface {
	InstallFromGitHub(ctx context.Context, owner uint, url, ref, path string) (*appskill.SkillInstallResult, error)
}

// skillInstallRuntime 固定本轮安装归属的用户，防止跨用户写入。
type skillInstallRuntime struct {
	owner    uint
	installs int
}

// addSkillInstallTool 为支持工具调用的路由注册内置技能安装能力。
// 不依赖用户是否选中了某个技能：安装技能本身就是内置技能，任意对话都可调用。
func (s *Service) addSkillInstallTool(runtime selectedToolRuntime, owner uint, route *channel.ResolvedRoute) selectedToolRuntime {
	if runtime.schemas == nil || owner == 0 || !supportsSkillFileTool(route) {
		return runtime
	}
	if _, ok := s.skillResolver.(skillInstaller); !ok {
		return runtime
	}
	definition := llm.ToolDefinition{
		Name: installSkillToolName,
		Description: "从公开 GitHub 仓库安装技能到当前用户技能库。只在用户明确要求安装技能时调用；" +
			"安装单位是包含 SKILL.md 的目录，仓库含多个技能时返回候选目录，需让用户选择后携带 path 重试。" +
			"安装位置固定为当前用户，不执行仓库中的脚本。",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"url":{"type":"string","description":"公开 GitHub 仓库、目录或 SKILL.md 的 HTTPS 地址","maxLength":4096},"ref":{"type":"string","description":"可选：分支、标签或完整提交 SHA","maxLength":255},"path":{"type":"string","description":"可选：仓库内包含 SKILL.md 的目录，候选多个时必填","maxLength":1024}},"required":["url"],"additionalProperties":false}`),
	}
	// 生成路由切换时会复用原始工具集合，不能修改其切片或映射。
	runtime.definitions = append(append([]llm.ToolDefinition(nil), runtime.definitions...), definition)
	schemas := make(map[string]json.RawMessage, len(runtime.schemas)+1)
	for name, schema := range runtime.schemas {
		schemas[name] = schema
	}
	schemas[definition.Name] = definition.InputSchema
	runtime.schemas = schemas
	runtime.skillInstall = &skillInstallRuntime{owner: owner}
	return runtime
}

func skillInstallRuntimeForInput(input llm.GenerateInput, runtime selectedToolRuntime) *skillInstallRuntime {
	if runtime.skillInstall != nil && !input.DisableTools {
		for _, definition := range input.Tools {
			if definition.Name == installSkillToolName {
				return runtime.skillInstall
			}
		}
	}
	return nil
}

func (s *Service) executeInstallSkill(ctx context.Context, input ExecuteToolInput) (string, error) {
	runtime := input.skillInstall
	installer, ok := s.skillResolver.(skillInstaller)
	if !ok || runtime == nil || runtime.owner == 0 || runtime.owner != input.UserID {
		return "", errors.New("本轮无法安装技能")
	}
	if runtime.installs >= maxSkillInstallsPerTurn {
		return "", fmt.Errorf("本轮技能安装次数已达上限（%d 次）", maxSkillInstallsPerTurn)
	}
	var args struct {
		URL  string `json:"url"`
		Ref  string `json:"ref"`
		Path string `json:"path"`
	}
	if err := json.Unmarshal([]byte(input.ArgumentsJSON), &args); err != nil {
		return "", errors.New("无效的技能安装参数")
	}
	url := strings.TrimSpace(args.URL)
	if url == "" {
		return "", errors.New("缺少 GitHub 地址")
	}
	runtime.installs++
	result, err := installer.InstallFromGitHub(ctx, runtime.owner, url, strings.TrimSpace(args.Ref), strings.TrimSpace(args.Path))
	if err != nil {
		return "", err
	}
	if result.NeedsPath {
		raw, marshalErr := json.Marshal(struct {
			Status     string   `json:"status"`
			Candidates []string `json:"candidates"`
			Message    string   `json:"message"`
		}{
			Status:     "need_path",
			Candidates: result.Candidates,
			Message:    "仓库包含多个技能目录，请把候选目录展示给用户并通过 path 参数指定其中一个，不要自行挑选。",
		})
		return string(raw), marshalErr
	}
	skill := result.Skill
	if skill == nil {
		return "", errors.New("技能安装失败")
	}
	raw, marshalErr := json.Marshal(struct {
		Status string `json:"status"`
		Skill  struct {
			ID          uint   `json:"id"`
			Name        string `json:"name"`
			Trigger     string `json:"trigger"`
			Description string `json:"description"`
		} `json:"skill"`
	}{
		Status: "installed",
		Skill: struct {
			ID          uint   `json:"id"`
			Name        string `json:"name"`
			Trigger     string `json:"trigger"`
			Description string `json:"description"`
		}{ID: skill.ID, Name: skill.Title, Trigger: skill.Trigger, Description: skill.Description},
	})
	return string(raw), marshalErr
}
