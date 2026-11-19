package conversation

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/channel"
	appskill "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/skill"
	domainskill "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/skill"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/config"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/llm"
)

type skillInstallResolverStub struct {
	skillResolver
	installs       int
	owner          uint
	url, ref, path string
	result         *appskill.SkillInstallResult
	err            error
}

func (s *skillInstallResolverStub) InstallFromGitHub(_ context.Context, owner uint, url, ref, path string) (*appskill.SkillInstallResult, error) {
	s.installs++
	s.owner, s.url, s.ref, s.path = owner, url, ref, path
	return s.result, s.err
}

func installedSkillResult() *appskill.SkillInstallResult {
	return &appskill.SkillInstallResult{Skill: &domainskill.Skill{
		ID: 3, OwnerUserID: 7, Scope: domainskill.ScopeUser, Enabled: true, Title: "pdf-tools", Trigger: "pdf-tools",
	}}
}

func TestSkillInstallToolRegistration(t *testing.T) {
	resolver := &skillInstallResolverStub{result: installedSkillResult()}
	service := &Service{cfg: config.NewRuntime(config.Config{}), skillResolver: resolver}
	base := selectedToolRuntime{schemas: map[string]json.RawMessage{}}
	runtime := service.addSkillInstallTool(base, 7, &channel.ResolvedRoute{})
	if runtime.skillInstall == nil || runtime.skillInstall.owner != 7 {
		t.Fatal("未注册技能安装能力")
	}
	if len(runtime.definitions) != 1 || runtime.definitions[0].Name != installSkillToolName {
		t.Fatalf("工具定义异常：%+v", runtime.definitions)
	}
	if len(base.schemas) != 0 {
		t.Fatal("改写了路由共享的 schema")
	}
	if skillInstallRuntimeForInput(llm.GenerateInput{Tools: runtime.definitions, DisableTools: true}, runtime) != nil {
		t.Fatal("禁用工具的请求仍可安装")
	}
	// 不支持工具调用的媒体协议不注册安装能力
	media := service.addSkillInstallTool(base, 7, &channel.ResolvedRoute{Protocol: llm.AdapterOpenAIImageGenerations})
	if media.skillInstall != nil {
		t.Fatal("媒体协议不应注册安装能力")
	}
}

func TestSkillInstallToolExecution(t *testing.T) {
	resolver := &skillInstallResolverStub{result: installedSkillResult()}
	service := &Service{cfg: config.NewRuntime(config.Config{}), skillResolver: resolver}
	runtime := service.addSkillInstallTool(selectedToolRuntime{schemas: map[string]json.RawMessage{}}, 7, &channel.ResolvedRoute{})
	call := func(user uint, args string) llm.ToolResult {
		t.Helper()
		ret := service.executeAssistantToolCalls(t.Context(), executeAssistantToolCallsInput{
			UserID: user, Ephemeral: true, ToolSchemas: runtime.schemas, SkillInstall: runtime.skillInstall,
			ResultTokenBudget: 100000,
			ToolCalls:         []llm.ToolCall{{ToolCallID: "install-1", ToolName: installSkillToolName, ArgumentsJSON: args}},
		})
		if ret.FatalErr != nil || len(ret.ToolResults) != 1 {
			t.Fatalf("异常工具结果：%+v", ret)
		}
		return ret.ToolResults[0]
	}

	result := call(7, `{"url":"https://github.com/owner/repo/tree/main/skills/pdf","path":"skills/pdf"}`)
	var installed struct {
		Status string `json:"status"`
		Skill  struct {
			Name string `json:"name"`
		} `json:"skill"`
	}
	if result.Status != "success" || json.Unmarshal([]byte(result.OutputJSON), &installed) != nil ||
		installed.Status != "installed" || installed.Skill.Name != "pdf-tools" {
		t.Fatalf("安装结果异常：%+v", result)
	}
	if resolver.owner != 7 || resolver.path != "skills/pdf" || !strings.Contains(resolver.url, "github.com/owner/repo") {
		t.Fatalf("安装参数异常：%+v", resolver)
	}

	// 仓库含多个技能：返回候选目录而不是擅自安装
	resolver.result = &appskill.SkillInstallResult{NeedsPath: true, Candidates: []string{"skills/a", "skills/b"}}
	needsPath := call(7, `{"url":"https://github.com/owner/repo"}`)
	var selection struct {
		Status     string   `json:"status"`
		Candidates []string `json:"candidates"`
	}
	if needsPath.Status != "success" || json.Unmarshal([]byte(needsPath.OutputJSON), &selection) != nil ||
		selection.Status != "need_path" || len(selection.Candidates) != 2 {
		t.Fatalf("候选目录结果异常：%+v", needsPath)
	}

	// 归属用户不匹配时拒绝执行，且不会触达技能服务
	before := resolver.installs
	denied := call(8, `{"url":"https://github.com/owner/repo"}`)
	if denied.Status == "success" || resolver.installs != before {
		t.Fatalf("跨用户安装未被拒绝：%+v", denied)
	}
}
