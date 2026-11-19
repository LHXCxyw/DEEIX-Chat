package skill

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	domainskill "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/skill"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
	"gopkg.in/yaml.v3"
)

const (
	MaxImportZIPBytes = 10 << 20
	maxExpandedBytes  = 32 << 20
	maxArchiveEntries = 1000
	maxResourceBytes  = 1 << 20
	maxSkillBytes     = 4 << 20
	maxResources      = 64
)

// importLimits 描述一次导入的归档体积、展开体积与条目上限。
type importLimits struct {
	archiveBytes  int64
	expandedBytes int64
	entries       int
}

var (
	uploadImportLimits = importLimits{MaxImportZIPBytes, maxExpandedBytes, maxArchiveEntries}
	// githubImportLimits 仅用于兼容升级前暂存的 GitHub 归档。
	githubImportLimits = uploadImportLimits
)

func importLimitsFor(github bool) importLimits {
	if github {
		return githubImportLimits
	}
	return uploadImportLimits
}

// safeArchivePath 仅接受无歧义的相对路径，不清洗或重写用户输入。
func safeArchivePath(name string) bool {
	if name == "" || len(name) > 1024 || !utf8.ValidString(name) {
		return false
	}
	for _, ch := range name {
		if unicode.IsControl(ch) || unicode.Is(unicode.Cf, ch) || strings.ContainsRune(`\:<>"|?*`, ch) {
			return false
		}
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." || part == ".." || len(part) > 255 || strings.TrimSpace(part) != part || strings.HasSuffix(part, ".") {
			return false
		}
		base, _, _ := strings.Cut(strings.ToUpper(part), ".")
		base = strings.TrimRight(base, " ")
		switch base {
		case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
			return false
		}
		if strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT") {
			if tail := strings.TrimPrefix(strings.TrimPrefix(base, "COM"), "LPT"); tail != "" && strings.Contains("1 2 3 4 5 6 7 8 9 ¹ ² ³", tail) && utf8.RuneCountInString(tail) == 1 {
				return false
			}
		}
	}
	return true
}

func indexImportZIP(data []byte, stripWrapper bool, limits importLimits) (map[string]*zip.File, error) {
	if int64(len(data)) > limits.archiveBytes {
		return nil, ErrImportTooLarge
	}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(archive.File) == 0 {
		return nil, ErrInvalidSkill
	}
	if len(archive.File) > limits.entries {
		return nil, ErrImportTooLarge
	}
	type node struct {
		name          string
		dir, explicit bool
	}
	paths := make(map[string]node)
	files := make(map[string]*zip.File)
	var expanded uint64
	folder := ""
	fold := cases.Fold()
	for _, f := range archive.File {
		mode := f.Mode()
		isDir := mode.IsDir()
		name := strings.TrimSuffix(f.Name, "/")
		if !safeArchivePath(name) || isDir != strings.HasSuffix(f.Name, "/") || (mode.Type() != 0 && mode.Type() != fs.ModeDir) ||
			f.Flags&1 != 0 || (f.Method != zip.Store && f.Method != zip.Deflate) || (isDir && f.UncompressedSize64 != 0) {
			return nil, ErrInvalidSkill
		}
		if f.UncompressedSize64 > uint64(limits.expandedBytes)-expanded {
			return nil, ErrImportTooLarge
		}
		expanded += f.UncompressedSize64
		for current := name; current != "."; current = path.Dir(current) {
			key := norm.NFC.String(fold.String(current))
			explicit := current == name
			dir := !explicit || isDir
			old, exists := paths[key]
			if exists && (old.name != current || old.dir != dir || (explicit && old.explicit)) {
				return nil, ErrInvalidSkill
			}
			paths[key] = node{current, dir, explicit || old.explicit}
		}
		if stripWrapper {
			outer, inner, found := strings.Cut(name, "/")
			if folder != "" && folder != outer || !found && !isDir {
				return nil, ErrInvalidSkill
			}
			folder, name = outer, inner
		}
		if !isDir {
			files[name] = f
		}
	}

	return files, nil
}

func importCandidates(files map[string]*zip.File, scope string, exact bool) []string {
	paths := make([]string, 0)
	for name := range files {
		if path.Base(name) != "SKILL.md" {
			continue
		}
		dir := path.Dir(name)
		if dir == scope || !exact && (scope == "." || strings.HasPrefix(dir, scope+"/")) {
			paths = append(paths, dir)
		}
	}
	sort.Strings(paths)
	return paths
}

func parseImportZIP(ctx context.Context, data []byte, skillPath string, stripWrapper bool, limits importLimits) (WriteInput, []domainskill.File, error) {
	files, err := indexImportZIP(data, stripWrapper, limits)
	if err != nil {
		return WriteInput{}, nil, err
	}
	if skillPath == "" {
		paths := importCandidates(files, ".", false)
		if len(paths) != 1 {
			return WriteInput{}, nil, ErrInvalidSkill
		}
		skillPath = paths[0]
	}
	return readImportZIP(ctx, files, skillPath, limits)
}

// 根目录传空表示只验证归档，不选取技能。
func readImportZIP(ctx context.Context, files map[string]*zip.File, root string, limits importLimits) (WriteInput, []domainskill.File, error) {
	var input WriteInput
	main := ""
	if root != "" {
		if root != "." && !safeArchivePath(root) {
			return input, nil, ErrInvalidSkill
		}
		main = path.Join(root, "SKILL.md")
		if files[main] == nil || files[main].UncompressedSize64 > maxResourceBytes {
			return input, nil, ErrInvalidSkill
		}
	}
	resources := make([]domainskill.File, 0)
	var resourceBytes uint64
	var actual int64
	for name, f := range files {
		if err := ctx.Err(); err != nil {
			return input, nil, err
		}
		selected := false
		if root != "" && name != main {
			for dir := path.Dir(name); ; dir = path.Dir(dir) {
				if dir == root {
					selected = true
					break
				}
				if dir == "." || files[path.Join(dir, "SKILL.md")] != nil {
					break
				}
			}
		}
		if root != "" && !selected && name != main {
			// 只读取所选技能：ZIP 在暂存前已整包校验；GitHub 归档体积大，
			// 未选中的文件不再解压，避免整包读取触发体积误判。
			continue
		}
		if selected {
			if len(resources) >= maxResources || f.UncompressedSize64 > maxResourceBytes || f.UncompressedSize64 > maxSkillBytes-resourceBytes {
				return input, nil, ErrImportTooLarge
			}
			resourceBytes += f.UncompressedSize64
		}
		reader, err := f.Open()
		if err != nil {
			return input, nil, ErrInvalidSkill
		}
		limited := io.LimitReader(reader, min(limits.expandedBytes-actual, int64(f.UncompressedSize64))+1)
		var data []byte
		var count int64
		if name == main || selected {
			data, err = io.ReadAll(limited)
			count = int64(len(data))
		} else {
			count, err = io.Copy(io.Discard, limited)
		}
		reader.Close()
		if err != nil || count != int64(f.UncompressedSize64) || count > limits.expandedBytes-actual {
			return input, nil, ErrInvalidSkill
		}
		actual += count
		if name == main {
			input, err = importedMarkdown(data, root)
			if err != nil {
				return input, nil, err
			}
		} else if selected {
			if root != "." {
				name = strings.TrimPrefix(name, root+"/")
			}
			resources = append(resources, domainskill.File{Path: name, SizeBytes: count, IsText: domainskill.IsTextContent(data), Content: data})
		}
	}
	sort.Slice(resources, func(i, j int) bool { return resources[i].Path < resources[j].Path })
	return input, resources, nil
}

func importedMarkdown(data []byte, root string) (WriteInput, error) {
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 || utf8.RuneCount(data) > maxSkillMarkdownLength || strings.TrimSpace(string(data)) == "" {
		return WriteInput{}, ErrInvalidSkill
	}
	name := path.Base(root)
	if name == "." {
		name = "skill"
	}
	input := WriteInput{Title: name, Trigger: name, Markdown: string(data)}
	text := strings.TrimPrefix(strings.ReplaceAll(input.Markdown, "\r\n", "\n"), "\ufeff")
	if _, body, ok := strings.Cut(text, "\n"); ok && strings.HasPrefix(text, "---\n") {
		lines := strings.Split(body, "\n")
		end := 0
		for end < len(lines) && lines[end] != "---" {
			end++
		}
		if end == len(lines) {
			return WriteInput{}, ErrInvalidSkill
		}
		var doc yaml.Node
		if err := yaml.Unmarshal([]byte(strings.Join(lines[:end], "\n")), &doc); err != nil {
			return WriteInput{}, ErrInvalidSkill
		}
		if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
			return WriteInput{}, ErrInvalidSkill
		}
		fields := doc.Content[0].Content
		seen := make(map[string]bool)
		for i := 0; i < len(fields); i += 2 {
			key, value := fields[i], fields[i+1]
			if key.Kind != yaml.ScalarNode || key.Tag != "!!str" || seen[key.Value] {
				return WriteInput{}, ErrInvalidSkill
			}
			seen[key.Value] = true
			if key.Value != "name" && key.Value != "description" {
				continue
			}
			if value.Kind != yaml.ScalarNode || value.Tag != "!!str" || strings.ContainsRune(value.Value, 0) {
				return WriteInput{}, ErrInvalidSkill
			}
			if key.Value == "name" {
				input.Title, input.Trigger = value.Value, value.Value
			} else {
				input.Description = value.Value
			}
		}
	}
	return input, nil
}
