package conversation

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/channel"
	model "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/conversation"
	domainskill "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/skill"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/config"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/llm"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
)

type skillFileResolverStub struct {
	skillResolver
	skill                 domainskill.Skill
	files                 []domainskill.File
	resolves, lists, gets int
}

func (s *skillFileResolverStub) ResolveAvailable(_ context.Context, owner, id uint) (*domainskill.Skill, error) {
	s.resolves++
	if s.skill.Scope == domainskill.ScopeBuiltin {
		if s.skill.ID != id {
			return nil, ErrSkillNotFound
		}
		return &s.skill, nil
	}
	if s.skill.OwnerUserID != owner || s.skill.ID != id {
		return nil, ErrSkillNotFound
	}
	return &s.skill, nil
}

func (s *skillFileResolverStub) ListFiles(_ context.Context, owner, id uint) ([]domainskill.File, error) {
	s.lists++
	if s.skill.OwnerUserID != owner || s.skill.ID != id {
		return nil, ErrSkillNotFound
	}
	return s.metadata(), nil
}

func (s *skillFileResolverStub) ListBuiltinFiles(_ context.Context, id uint) ([]domainskill.File, error) {
	s.lists++
	if s.skill.Scope != domainskill.ScopeBuiltin || s.skill.ID != id {
		return nil, ErrSkillNotFound
	}
	return s.metadata(), nil
}

func (s *skillFileResolverStub) metadata() []domainskill.File {
	files := make([]domainskill.File, 0, len(s.files))
	for _, f := range s.files {
		files = append(files, domainskill.File{Path: f.Path, SizeBytes: int64(len(f.Content)), IsText: f.IsText})
	}
	return files
}

func (s *skillFileResolverStub) GetBuiltinFile(_ context.Context, id uint, path string) (*domainskill.File, error) {
	if s.skill.Scope != domainskill.ScopeBuiltin || s.skill.ID != id {
		return nil, ErrSkillNotFound
	}
	for i := range s.files {
		if s.files[i].Path == path {
			return &s.files[i], nil
		}
	}
	return nil, ErrSkillNotFound
}

func (s *skillFileResolverStub) GetFile(_ context.Context, owner, id uint, path string) (*domainskill.File, error) {
	s.gets++
	if s.skill.OwnerUserID != owner || s.skill.ID != id {
		return nil, ErrSkillNotFound
	}
	for i := range s.files {
		if s.files[i].Path == path {
			return &s.files[i], nil
		}
	}
	return nil, ErrSkillNotFound
}

func testSkillFileService(text string) (*Service, *skillFileResolverStub) {
	resolver := &skillFileResolverStub{
		skill: domainskill.Skill{ID: 2, OwnerUserID: 1, Scope: domainskill.ScopeUser, Enabled: true, Markdown: "See notes.txt"},
		files: []domainskill.File{{Path: "notes.txt", Content: []byte(text), IsText: true}, {Path: "binary.txt", Content: []byte{0, 1}}},
	}
	return &Service{cfg: config.NewRuntime(config.Config{}), skillResolver: resolver}, resolver
}

func TestSkillFileToolRegistration(t *testing.T) {
	service, resolver := testSkillFileService("text")
	base := selectedToolRuntime{schemas: map[string]json.RawMessage{}}
	for _, tc := range []struct {
		name, protocol, capabilities string
		modify                       func(*domainskill.Skill)
		binaryOnly                   bool
		want                         bool
	}{
		{name: "eligible", want: true},
		{name: "disabled", modify: func(s *domainskill.Skill) { s.Enabled = false }},
		{name: "foreign", modify: func(s *domainskill.Skill) { s.OwnerUserID++ }},
		// 内置技能向所有用户开放，可读取其资源
		{name: "builtin", modify: func(s *domainskill.Skill) { s.Scope = domainskill.ScopeBuiltin }, want: true},
		{name: "media protocol", protocol: llm.AdapterOpenAIImageGenerations},
		{name: "tool calling disabled", capabilities: `{"toolCalling":false}`},
		{name: "binary with text extension", binaryOnly: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			skill := resolver.skill
			if tc.modify != nil {
				tc.modify(&skill)
			}
			if tc.binaryOnly {
				resolver.files = resolver.files[1:]
			}
			route := &channel.ResolvedRoute{Protocol: tc.protocol, ModelCapabilitiesJSON: tc.capabilities}
			runtime := service.addSkillFileTool(t.Context(), base, &skillPrompts{Skills: []domainskill.Skill{skill}}, 1, route)
			if got := runtime.skillFiles != nil && len(runtime.definitions) == 1; got != tc.want {
				t.Fatalf("声明工具 = %v，预期 %v", got, tc.want)
			}
			if len(base.schemas) != 0 {
				t.Fatal("改写了路由共享的 schema")
			}
			if skillFileRuntimeForInput(llm.GenerateInput{Tools: runtime.definitions, DisableTools: true}, runtime) != nil {
				t.Fatal("禁用工具的请求仍可读取")
			}
		})
	}
}

func TestSkillFileToolManifestBudget(t *testing.T) {
	for _, pathBytes := range []int{12, 900} {
		service, resolver := testSkillFileService("text")
		for i := range maxSkillFilesToInspect - len(resolver.files) {
			resolver.files = append(resolver.files, domainskill.File{
				Path: fmt.Sprintf("%d-%s.txt", i, strings.Repeat("a", pathBytes)), Content: []byte("text"), IsText: true,
			})
		}
		runtime := service.addSkillFileTool(t.Context(), selectedToolRuntime{schemas: map[string]json.RawMessage{}},
			&skillPrompts{Skills: []domainskill.Skill{resolver.skill}}, 1, &channel.ResolvedRoute{})
		if runtime.skillFiles == nil {
			t.Fatal("缺少技能资源运行时")
		}
		var entries []struct {
			Path string `json:"path"`
		}
		manifest := runtime.skillFiles.manifest
		if err := json.Unmarshal([]byte(manifest), &entries); err != nil || len(entries) == 0 || entries[0].Path != "notes.txt" {
			t.Fatalf("清单内容无效：%v", err)
		}
		if len(manifest) > maxSkillManifestBytes || len(entries) > maxSkillManifestEntries || resolver.gets != 0 || strings.Contains(manifest, "binary.txt") {
			t.Fatalf("清单超限或预读了正文：字节数 %d，条目数 %d，读取次数 %d", len(manifest), len(entries), resolver.gets)
		}
		if pathBytes == 12 && len(entries) != maxSkillManifestEntries {
			t.Fatalf("条目预算未正确应用：%d", len(entries))
		}
		if pathBytes == 900 && len(entries) >= maxSkillManifestEntries {
			t.Fatalf("字节预算未正确应用：%d", len(entries))
		}
	}
}

func TestSkillFileToolReadBoundsAndFreshAuthorization(t *testing.T) {
	text := strings.Repeat("a", skillFileChunkBytes-1) + "中文结尾"
	service, resolver := testSkillFileService(text)
	runtime := service.addSkillFileTool(t.Context(), selectedToolRuntime{schemas: map[string]json.RawMessage{}},
		&skillPrompts{Skills: []domainskill.Skill{resolver.skill}}, 1, &channel.ResolvedRoute{})
	ledger := newToolExecutionLedger()
	read := func(user uint, args string) llm.ToolResult {
		t.Helper()
		ret := service.executeAssistantToolCalls(t.Context(), executeAssistantToolCallsInput{
			UserID: user, Ephemeral: true, ToolSchemas: runtime.schemas, SkillFiles: runtime.skillFiles,
			Ledger: ledger, ResultTokenBudget: 100000,
			ToolCalls: []llm.ToolCall{{ToolCallID: "read-1", ToolName: readSkillFileToolName, ArgumentsJSON: args}},
		})
		if ret.FatalErr != nil || len(ret.ToolResults) != 1 || len(ret.MCPToolUsage) != 0 {
			t.Fatalf("异常工具结果：%+v", ret)
		}
		return ret.ToolResults[0]
	}
	decode := func(result llm.ToolResult) skillFileChunk {
		t.Helper()
		var chunk skillFileChunk
		if result.Status != "success" || json.Unmarshal([]byte(result.OutputJSON), &chunk) != nil {
			t.Fatalf("无效文本分块：%+v", result)
		}
		return chunk
	}
	const start = `{"skill_id":2,"path":"notes.txt"}`
	first := decode(read(1, start))
	if !utf8.ValidString(first.Content) || len(first.Content) != skillFileChunkBytes-1 || first.NextOffset == nil || *first.NextOffset != len(first.Content) {
		t.Fatalf("首块 UTF-8 边界错误，长度 %d", len(first.Content))
	}
	second := decode(read(1, fmt.Sprintf(`{"skill_id":2,"path":"notes.txt","offset":%d}`, *first.NextOffset)))
	if second.NextOffset != nil || first.Content+second.Content != text {
		t.Fatalf("分页未还原原文：%+v", second)
	}
	for _, args := range []string{
		`{"skill_id":3,"path":"notes.txt"}`, `{"skill_id":2,"path":"../notes.txt"}`,
		`{"skill_id":2,"path":"binary.txt"}`, `{"skill_id":2,"path":"notes.txt","offset":8192}`,
	} {
		if result := read(1, args); result.Status != "error" {
			t.Fatalf("应拒绝 %s", args)
		}
	}
	if result := read(2, start); result.Status != "error" {
		t.Fatal("未拒绝其他用户")
	}
	resolver.skill.Enabled = false
	calls := resolver.gets
	if result := read(1, start); result.Status != "error" || resolver.gets != calls {
		t.Fatal("停用后仍读取，或回放了缓存结果")
	}
	resolver.skill.Enabled = true
	decode(read(1, start))
	if result := read(1, start); result.Status != "error" || !strings.Contains(result.Error, "上限") {
		t.Fatalf("未执行本轮总次数上限：%+v", result)
	}
}

type skillFileConversationRepo struct {
	repository.ConversationRepository
	project        string
	toolCallWrites int
}

func (r *skillFileConversationRepo) GetConversationByUser(_ context.Context, id, user uint) (*model.Conversation, error) {
	return &model.Conversation{ID: id, UserID: user, Status: "active", ProjectPublicID: r.project}, nil
}

func TestSkillFileToolPersistedConversationDispatch(t *testing.T) {
	for _, project := range []string{"", "project-id"} {
		name := "ordinary"
		if project != "" {
			name = "project"
		}
		t.Run(name, func(t *testing.T) {
			service, resolver := testSkillFileService("notes")
			repo := &skillFileConversationRepo{project: project}
			service.repo = repo
			base, err := service.resolveSelectedToolRuntime(t.Context(), nil)
			if err != nil {
				t.Fatal(err)
			}
			base = base.withAgentFilePermissions(AgentPermissions{}, project != "")
			runtime := service.addSkillFileTool(t.Context(), base, &skillPrompts{Skills: []domainskill.Skill{resolver.skill}}, 1, &channel.ResolvedRoute{})
			input := executeAssistantToolCallsInput{
				UserID: 1, ConversationID: 7, ProjectPublicID: project, MessageID: 10, RunID: "run",
				ToolSchemas: runtime.schemas, SkillFiles: runtime.skillFiles, ResultTokenBudget: 1000,
				ToolCalls: []llm.ToolCall{{ToolCallID: "read-1", ToolName: readSkillFileToolName, ArgumentsJSON: `{"skill_id":2,"path":"notes.txt"}`}},
			}
			result := service.executeAssistantToolCalls(t.Context(), input)
			if result.FatalErr != nil || len(result.Rows) != 1 || result.Rows[0].Status != "success" || repo.toolCallWrites != 1 {
				t.Fatalf("持久化会话读取失败：%+v，写入 %d", result, repo.toolCallWrites)
			}
			input.SkillFiles = nil // 同一用户的下一轮未选择技能，即使模型伪造调用也不能读取。
			gets := resolver.gets
			result = service.executeAssistantToolCalls(t.Context(), input)
			if result.FatalErr == nil || resolver.gets != gets || repo.toolCallWrites != 1 {
				t.Fatalf("无本轮授权的调用未被拦截：%+v", result)
			}
		})
	}
}

func (r *skillFileConversationRepo) CreateConversationToolCall(context.Context, *model.ToolCall) error {
	r.toolCallWrites++
	return nil
}

type skillFileRouteStub struct {
	routeResolver
	route *channel.ResolvedRoute
}

func (s skillFileRouteStub) ResolveRoute(context.Context, channel.ResolveRouteInput) (*channel.ResolvedRoute, error) {
	return s.route, nil
}

func (skillFileRouteStub) MarkRouteSuccess(context.Context, *channel.ResolvedRoute)        {}
func (skillFileRouteStub) MarkRouteFailure(context.Context, *channel.ResolvedRoute, error) {}

type skillFileGatewayStub struct {
	llmGateway
	inputs           []llm.GenerateInput
	output           *llm.GenerateOutput
	onGenerateStream func(llm.GenerateInput)
}

func (s *skillFileGatewayStub) GenerateStream(_ context.Context, _ llm.RouteConfig, input llm.GenerateInput, _ func(llm.GenerateStreamEvent) error) (*llm.GenerateOutput, error) {
	s.onGenerateStream(input)
	s.inputs = append(s.inputs, input)
	return s.output, nil
}

func TestSkillFileToolTemporaryChatRoundTrip(t *testing.T) {
	service, _ := testSkillFileService("resource-text")
	service.routeResolver = skillFileRouteStub{route: &channel.ResolvedRoute{PlatformModelName: "model", UpstreamModel: "model", Protocol: llm.AdapterOpenAIChatCompletions}}
	repo := &skillFileConversationRepo{}
	service.repo = repo
	gateway := &skillFileGatewayStub{}
	gateway.onGenerateStream = func(input llm.GenerateInput) {
		switch len(gateway.inputs) {
		case 0:
			if len(input.Tools) != 1 || input.Tools[0].Name != readSkillFileToolName {
				t.Fatalf("临时对话工具声明：%+v", input.Tools)
			}
			gateway.output = &llm.GenerateOutput{ToolCalls: []llm.ToolCall{{ToolCallID: "read-1", ToolName: readSkillFileToolName, ArgumentsJSON: `{"skill_id":2,"path":"notes.txt"}`}}}
		case 1:
			results := input.Messages[len(input.Messages)-1].ToolResults
			if len(results) != 1 || !strings.Contains(results[0].OutputJSON, "resource-text") {
				t.Fatalf("工具结果未回灌：%+v", results)
			}
			gateway.output = &llm.GenerateOutput{Text: "ok"}
		default:
			t.Fatal("上游调用超过预期次数")
		}
	}
	service.llmClient = gateway
	_, err := service.StreamTemporaryChat(t.Context(), TemporaryChatInput{
		UserID: 1, SessionID: "session", ClientRunID: "run", Model: "model",
		SkillIDs: []uint{2}, Messages: []TemporaryChatMessage{{Role: "user", Content: "read notes"}},
	}, nil)
	if err != nil || len(gateway.inputs) != 2 || repo.toolCallWrites != 0 {
		t.Fatalf("临时对话读取失败：err=%v，调用=%d，持久化=%d", err, len(gateway.inputs), repo.toolCallWrites)
	}
}
