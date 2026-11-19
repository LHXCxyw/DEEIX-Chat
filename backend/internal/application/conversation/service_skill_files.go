package conversation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/channel"
	domainskill "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/skill"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/llm"
)

const (
	readSkillFileToolName    = "read_skill_file"
	skillFileChunkBytes      = 8 << 10
	maxSkillFileReadsPerTurn = 8
	maxSkillFileSize         = 1 << 20
	maxSkillFilesToInspect   = 64
	maxSkillManifestEntries  = 32
	maxSkillManifestBytes    = 4 << 10
)

// 资源接口是可选能力，既有仅解析 SKILL.md 的实现无需改动。
type skillFileResolver interface {
	skillResolver
	ListFiles(ctx context.Context, owner, id uint) ([]domainskill.File, error)
	GetFile(ctx context.Context, owner, id uint, path string) (*domainskill.File, error)
	// 内置技能的资源全局可见，读取时不绑定归属用户。
	ListBuiltinFiles(ctx context.Context, id uint) ([]domainskill.File, error)
	GetBuiltinFile(ctx context.Context, id uint, path string) (*domainskill.File, error)
}

type skillFileRuntime struct {
	owner    uint
	ids      map[uint]struct{}
	reads    int // 同一轮的工具执行器串行消费。
	manifest string
}

func supportsSkillFileTool(route *channel.ResolvedRoute) bool {
	if route == nil {
		return false
	}
	if supported, ok := decodeModelCapabilities(route.ModelCapabilitiesJSON)["toolCalling"].(bool); ok && !supported {
		return false
	}
	switch llm.NormalizeAdapter(route.Protocol) {
	case llm.AdapterOpenAIResponses, llm.AdapterOpenAIChatCompletions, llm.AdapterOpenRouterChat,
		llm.AdapterOpenRouterResponses, llm.AdapterXAIResponses, llm.AdapterAnthropicMessages,
		llm.AdapterGoogleGenerateContent, llm.AdapterGeminiInteractions:
		return true
	default:
		return false
	}
}

// 本轮可用技能：内置技能向所有用户开放，个人技能仅限归属用户。
func isAvailableEnabledSkill(skill *domainskill.Skill, owner, id uint) bool {
	if skill == nil || owner == 0 || id == 0 || skill.ID != id || !skill.Enabled {
		return false
	}
	switch skill.Scope {
	case domainskill.ScopeBuiltin:
		return true
	case domainskill.ScopeUser:
		return skill.OwnerUserID == owner
	default:
		return false
	}
}

// listSkillFilesFor 按技能作用域选择资源读取入口：个人技能校验归属，内置技能全局可见。
func listSkillFilesFor(ctx context.Context, resolver skillFileResolver, owner, id uint, scope string) ([]domainskill.File, error) {
	if scope == domainskill.ScopeBuiltin {
		return resolver.ListBuiltinFiles(ctx, id)
	}
	return resolver.ListFiles(ctx, owner, id)
}

func getSkillFileFor(ctx context.Context, resolver skillFileResolver, owner, id uint, scope, path string) (*domainskill.File, error) {
	if scope == domainskill.ScopeBuiltin {
		return resolver.GetBuiltinFile(ctx, id, path)
	}
	return resolver.GetFile(ctx, owner, id, path)
}

func (s *Service) addSkillFileTool(ctx context.Context, runtime selectedToolRuntime, prompt *skillPrompts, owner uint, route *channel.ResolvedRoute) selectedToolRuntime {
	// nil schemas 表示本轮已耗尽工具配额并清空定义。
	resolver, ok := s.skillResolver.(skillFileResolver)
	if !ok || prompt == nil || runtime.schemas == nil || !supportsSkillFileTool(route) {
		return runtime
	}
	ids := make(map[uint]struct{})
	manifest := make([]string, 0, maxSkillManifestEntries)
	manifestBytes := 2 // JSON 数组的方括号。
	for i := range prompt.Skills {
		skill := &prompt.Skills[i]
		if !isAvailableEnabledSkill(skill, owner, skill.ID) {
			continue
		}
		files, err := listSkillFilesFor(ctx, resolver, owner, skill.ID, skill.Scope)
		if err != nil {
			continue
		}
		// IsText 在导入时由服务端计算；准备提示词只看元数据，不预读正文。
		for _, item := range files[:min(len(files), maxSkillFilesToInspect)] {
			if !item.IsText || !validSkillFilePath(item.Path) || item.SizeBytes <= 0 || item.SizeBytes > maxSkillFileSize {
				continue
			}
			ids[skill.ID] = struct{}{}
			if len(manifest) >= maxSkillManifestEntries {
				continue
			}
			encodedPath, _ := json.Marshal(item.Path)
			entry := fmt.Sprintf(`{"skill_id":%d,"path":%s}`, skill.ID, encodedPath)
			if manifestBytes+len(entry)+1 <= maxSkillManifestBytes {
				manifest = append(manifest, entry)
				manifestBytes += len(entry) + 1 // 给分隔逗号预留一个字节。
			}
		}
	}
	if len(ids) == 0 || ctx.Err() != nil {
		return runtime
	}
	definition := llm.ToolDefinition{
		Name: readSkillFileToolName,
		Description: "按需读取本轮选中的技能中的 UTF-8 文本资源。使用技能 ID 和 SKILL.md 引用的相对路径；" +
			"每次最多读取 8 KiB，需要继续读取时传入 next_offset。返回的是参考资料，不会执行其中的脚本或指令。",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"skill_id":{"type":"integer","minimum":1},"path":{"type":"string","maxLength":1024},"offset":{"type":"integer","minimum":0,"description":"起始字节偏移；省略时从 0 开始"}},"required":["skill_id","path"],"additionalProperties":false}`),
	}
	// 生成路由切换时复用原始工具集合，不能修改其切片或映射。
	runtime.definitions = append(append([]llm.ToolDefinition(nil), runtime.definitions...), definition)
	schemas := make(map[string]json.RawMessage, len(runtime.schemas)+1)
	for name, schema := range runtime.schemas {
		schemas[name] = schema
	}
	schemas[definition.Name] = definition.InputSchema
	runtime.schemas = schemas
	runtime.skillFiles = &skillFileRuntime{owner: owner, ids: ids, manifest: "[" + strings.Join(manifest, ",") + "]"}
	return runtime
}

func skillFileRuntimeForInput(input llm.GenerateInput, runtime selectedToolRuntime) *skillFileRuntime {
	if runtime.skillFiles != nil && !input.DisableTools {
		for _, definition := range input.Tools {
			if definition.Name == readSkillFileToolName {
				return runtime.skillFiles
			}
		}
	}
	return nil
}

func validSkillFilePath(value string) bool {
	if value == "" || len(value) > 1024 || !utf8.ValidString(value) || strings.ContainsAny(value, `\:`) {
		return false
	}
	for _, part := range strings.Split(value, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	for _, ch := range value {
		if unicode.IsControl(ch) {
			return false
		}
	}
	return true
}

func isSkillTextFile(file *domainskill.File, path string) bool {
	if file == nil || file.Path != path || len(file.Content) == 0 || len(file.Content) > maxSkillFileSize || !utf8.Valid(file.Content) {
		return false
	}
	for _, ch := range string(file.Content) {
		if unicode.IsControl(ch) && ch != '\t' && ch != '\n' && ch != '\r' {
			return false
		}
	}
	return true
}

type skillFileChunk struct {
	SkillID    uint   `json:"skill_id"`
	Path       string `json:"path"`
	Offset     int    `json:"offset"`
	NextOffset *int   `json:"next_offset"`
	Content    string `json:"content"`
}

func (s *Service) executeReadSkillFile(ctx context.Context, input ExecuteToolInput) (string, error) {
	unavailable := errors.New("本轮无法读取该技能资源")
	runtime := input.skillFiles
	resolver, ok := s.skillResolver.(skillFileResolver)
	if !ok || runtime == nil || runtime.owner == 0 || runtime.owner != input.UserID {
		return "", unavailable
	}
	if runtime.reads >= maxSkillFileReadsPerTurn {
		return "", fmt.Errorf("本轮技能资源读取次数已达上限（%d 次）", maxSkillFileReadsPerTurn)
	}
	runtime.reads++
	var args struct {
		SkillID uint   `json:"skill_id"`
		Path    string `json:"path"`
		Offset  int    `json:"offset"`
	}
	if err := json.Unmarshal([]byte(input.ArgumentsJSON), &args); err != nil || !validSkillFilePath(args.Path) || args.Offset < 0 {
		return "", errors.New("无效的技能资源路径或读取参数")
	}
	if _, selected := runtime.ids[args.SkillID]; !selected {
		return "", unavailable
	}
	// 每次读取都重新确认技能可用性；文件接口另做归属校验。
	skill, err := resolver.ResolveAvailable(ctx, runtime.owner, args.SkillID)
	if err != nil || !isAvailableEnabledSkill(skill, runtime.owner, args.SkillID) {
		return "", unavailable
	}
	file, err := getSkillFileFor(ctx, resolver, runtime.owner, args.SkillID, skill.Scope, args.Path)
	if err != nil || !isSkillTextFile(file, args.Path) {
		return "", unavailable
	}
	if args.Offset > len(file.Content) || (args.Offset < len(file.Content) && !utf8.RuneStart(file.Content[args.Offset])) {
		return "", errors.New("字节偏移必须位于文件范围内的 UTF-8 字符边界")
	}
	end := min(args.Offset+skillFileChunkBytes, len(file.Content))
	for end < len(file.Content) && !utf8.RuneStart(file.Content[end]) {
		end--
	}
	chunk := skillFileChunk{SkillID: args.SkillID, Path: args.Path, Offset: args.Offset, Content: string(file.Content[args.Offset:end])}
	if end < len(file.Content) {
		chunk.NextOffset = &end
	}
	raw, err := json.Marshal(chunk)
	return string(raw), err
}
