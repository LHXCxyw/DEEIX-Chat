package skill

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	githubOwner      = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9-]{0,38}$`)
	githubRepo       = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,100}$`)
	githubSHA        = regexp.MustCompile(`^[a-f0-9]{40}$`)
	errGitHubMissing = errors.New("GitHub 来源不存在")
)

// 固定主机、禁止重定向和环境代理，不使用身份凭证。
var skillGitHubClient = &http.Client{
	Timeout:       20 * time.Second,
	Transport:     &http.Transport{DisableCompression: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// githubTarget 描述一次 GitHub 安装解析结果：公开仓库、固定提交与技能候选目录。
// 安装只下载选中目录内的文件，不下载整个仓库归档，避免大型仓库触发体积上限。
type githubTarget struct {
	repo  string
	sha   string
	paths []string
}

type githubLink struct{ repo, kind, tail string }

type githubTreeEntry struct {
	Path string `json:"path"`
	Type string `json:"type"`
	Size int64  `json:"size"`
	SHA  string `json:"sha"`
}

func parseGitHubLink(raw string) (githubLink, error) {
	if len(raw) > 4096 {
		return githubLink{}, ErrInvalidSkill
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, "github.com") || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || !strings.HasPrefix(u.Path, "/") {
		return githubLink{}, ErrInvalidSkill
	}
	parts := strings.SplitN(strings.TrimSuffix(strings.TrimPrefix(u.Path, "/"), "/"), "/", 4)
	if len(parts) < 2 || !githubOwner.MatchString(parts[0]) || !githubRepo.MatchString(parts[1]) || parts[1] == "." || parts[1] == ".." {
		return githubLink{}, ErrInvalidSkill
	}
	if len(parts) == 2 {
		return githubLink{repo: parts[0] + "/" + parts[1]}, nil
	}
	if len(parts) != 4 || (parts[2] != "tree" && parts[2] != "blob") || !safeArchivePath(parts[3]) || (parts[2] == "blob" && path.Base(parts[3]) != "SKILL.md") {
		return githubLink{}, ErrInvalidSkill
	}
	return githubLink{repo: parts[0] + "/" + parts[1], kind: parts[2], tail: parts[3]}, nil
}

func validGitRef(ref string) bool {
	if len(ref) == 0 || len(ref) > 255 || strings.Contains(ref, "..") || strings.Contains(ref, "@{") || strings.ContainsAny(ref, " ~^:") || !safeArchivePath(ref) {
		return false
	}
	for part := range strings.SplitSeq(ref, "/") {
		if strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return ref != "@"
}

func escapeGitHubPath(p string) string {
	segments := strings.Split(p, "/")
	for i := range segments {
		segments[i] = url.PathEscape(segments[i])
	}
	return strings.Join(segments, "/")
}

// resolveGitHubTarget 解析仓库地址并列出技能候选目录。
// 只使用仓库元信息、ref 与 git tree API，不下载仓库归档。
func resolveGitHubTarget(ctx context.Context, client *http.Client, raw, ref, explicitPath string) (githubTarget, error) {
	link, err := parseGitHubLink(raw)
	if err != nil || (explicitPath != "" && explicitPath != "." && !safeArchivePath(explicitPath)) || (ref != "" && !validGitRef(ref)) {
		return githubTarget{}, ErrInvalidSkill
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	api := "https://api.github.com/repos/" + link.repo
	var info struct {
		Private       *bool  `json:"private"`
		Visibility    string `json:"visibility"`
		DefaultBranch string `json:"default_branch"`
	}
	if err := githubJSON(ctx, client, api, &info); err != nil {
		return githubTarget{}, githubSourceError(err)
	}
	if info.Private == nil || *info.Private || info.Visibility != "public" {
		return githubTarget{}, ErrGitHubSource
	}

	type option struct {
		ref, suffix string
		exact       bool
	}
	var options []option
	switch {
	case link.kind == "":
		if ref == "" {
			ref = "refs/heads/" + info.DefaultBranch
		}
		suffix := explicitPath
		if suffix == "" {
			suffix = "."
		}
		options = []option{{ref, suffix, false}}
	case ref != "":
		bare := strings.TrimPrefix(strings.TrimPrefix(ref, "refs/heads/"), "refs/tags/")
		suffix := explicitPath
		if suffix == "" {
			if link.tail == bare {
				suffix = "."
			} else {
				rest, ok := strings.CutPrefix(link.tail, bare+"/")
				if !ok {
					return githubTarget{}, ErrInvalidSkill
				}
				suffix = rest
			}
		}
		options = []option{{ref, suffix, link.kind == "blob"}}
	default:
		parts := strings.Split(link.tail, "/")
		// 限制自动拆分的 API 开销；深目录可使用显式 ref/path。
		if len(parts) > 12 {
			return githubTarget{}, ErrGitHubAmbiguous
		}
		for i := 1; i <= len(parts); i++ {
			if link.kind == "blob" && i == len(parts) {
				break
			}
			options = append(options, option{strings.Join(parts[:i], "/"), strings.Join(parts[i:], "/"), link.kind == "blob"})
		}
	}

	treeCache := map[string][]githubTreeEntry{}
	truncatedCache := map[string]bool{}
	matches := make(map[string]githubTarget)
	for _, opt := range options {
		if !validGitRef(opt.ref) {
			continue
		}
		suffix, exact := opt.suffix, opt.exact
		if exact && path.Base(suffix) != "SKILL.md" {
			if explicitPath == "" {
				continue
			}
			suffix = path.Join(explicitPath, "SKILL.md")
		}
		shas, err := githubRefSHAs(ctx, client, api, opt.ref)
		if err != nil {
			return githubTarget{}, githubSourceError(err)
		}
		for _, sha := range shas {
			entries, ok := treeCache[sha]
			if !ok {
				entries, truncatedCache[sha], err = githubCommitTree(ctx, client, api, sha)
				if err != nil {
					return githubTarget{}, githubSourceError(err)
				}
				if truncatedCache[sha] {
					return githubTarget{}, ErrGitHubUnavailable
				}
				treeCache[sha] = entries
			}
			dir := suffix
			if dir == "" {
				dir = "."
			}
			if exact {
				dir = path.Dir(suffix)
			}
			if exact && !hasGitHubEntry(entries, dir, "SKILL.md") {
				continue
			}
			paths := githubSkillCandidates(entries, dir)
			if len(paths) == 0 {
				continue
			}
			key := sha + "\x00" + dir
			matches[key] = githubTarget{repo: link.repo, sha: sha, paths: paths}
		}
	}
	if len(matches) == 0 {
		return githubTarget{}, ErrGitHubSource
	}
	if len(matches) > 1 {
		return githubTarget{}, ErrGitHubAmbiguous
	}
	for _, target := range matches {
		return target, nil
	}
	return githubTarget{}, ErrGitHubSource
}

func githubCommitTree(ctx context.Context, client *http.Client, api, sha string) ([]githubTreeEntry, bool, error) {
	data, err := githubGET(ctx, client, api+"/git/trees/"+sha+"?recursive=1", "application/vnd.github+json", 16<<20)
	if err != nil {
		return nil, false, err
	}
	var payload struct {
		Tree      []githubTreeEntry `json:"tree"`
		Truncated bool              `json:"truncated"`
	}
	if json.Unmarshal(data, &payload) != nil {
		return nil, false, ErrGitHubUnavailable
	}
	return payload.Tree, payload.Truncated, nil
}

func hasGitHubEntry(entries []githubTreeEntry, dir, name string) bool {
	target := name
	if dir != "." {
		target = dir + "/" + name
	}
	for _, entry := range entries {
		if entry.Path == target && entry.Type == "blob" {
			return true
		}
	}
	return false
}

// githubSkillCandidates 列出 scope 内所有包含 SKILL.md 的目录（仓库相对路径）。
func githubSkillCandidates(entries []githubTreeEntry, scope string) []string {
	seen := make(map[string]struct{})
	paths := make([]string, 0)
	for _, entry := range entries {
		if entry.Type != "blob" || path.Base(entry.Path) != "SKILL.md" {
			continue
		}
		dir := path.Dir(entry.Path)
		if scope != "." && dir != scope && !strings.HasPrefix(dir, scope+"/") {
			continue
		}
		if _, ok := seen[dir]; ok {
			continue
		}
		seen[dir] = struct{}{}
		paths = append(paths, dir)
	}
	sort.Strings(paths)
	return paths
}

// downloadGitHubSkillDirectory 只下载选中技能目录内的文件并在内存中合成 ZIP。
// 合成 ZIP 使用仓库相对路径，调用方以该目录作为技能根读取即可。
func downloadGitHubSkillDirectory(ctx context.Context, client *http.Client, repo, sha, dir string) ([]byte, error) {
	if !githubSHA.MatchString(sha) || (dir != "." && !safeArchivePath(dir)) {
		return nil, ErrInvalidSkill
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	api := "https://api.github.com/repos/" + repo
	entries, truncated, err := githubCommitTree(ctx, client, api, sha)
	if err != nil {
		return nil, githubSourceError(err)
	}
	if truncated {
		return nil, ErrGitHubUnavailable
	}
	// 嵌套技能目录独立安装，父技能不吸收其资源。
	nested := make(map[string]struct{})
	for _, entry := range entries {
		if entry.Type != "blob" || path.Base(entry.Path) != "SKILL.md" {
			continue
		}
		skillDir := path.Dir(entry.Path)
		if skillDir != dir && githubPathUnder(skillDir, dir) {
			nested[skillDir] = struct{}{}
		}
	}
	files := make([]githubTreeEntry, 0)
	total := int64(0)
	for _, entry := range entries {
		if entry.Type != "blob" || !githubPathUnder(entry.Path, dir) {
			continue
		}
		if githubPathUnderAny(entry.Path, nested) {
			continue
		}
		if entry.Size > maxResourceBytes {
			return nil, ErrImportTooLarge
		}
		// SKILL.md 之外最多 maxResources 个资源，总体积按单技能上限约束。
		if len(files) >= maxResources+1 || total+entry.Size > int64(maxSkillBytes)+maxResourceBytes {
			return nil, ErrImportTooLarge
		}
		total += entry.Size
		files = append(files, entry)
	}
	mainScope := ""
	if dir != "." {
		mainScope = dir
	}
	if len(files) == 0 || !hasGitHubEntry(files, mainScope, "SKILL.md") {
		return nil, ErrGitHubSource
	}

	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, entry := range files {
		content, err := githubBlob(ctx, client, api, entry.SHA)
		if err != nil {
			writer.Close()
			return nil, githubSourceError(err)
		}
		// 实际解压体积必须与 tree 声明一致，避免异常对象。
		if int64(len(content)) != entry.Size {
			writer.Close()
			return nil, ErrGitHubUnavailable
		}
		file, err := writer.Create(entry.Path)
		if err != nil {
			writer.Close()
			return nil, ErrGitHubUnavailable
		}
		if _, err := file.Write(content); err != nil {
			writer.Close()
			return nil, ErrGitHubUnavailable
		}
	}
	if err := writer.Close(); err != nil {
		return nil, ErrGitHubUnavailable
	}
	return buffer.Bytes(), nil
}

func githubPathUnder(candidate, dir string) bool {
	return dir == "." || candidate == dir || strings.HasPrefix(candidate, dir+"/")
}

func githubPathUnderAny(candidate string, dirs map[string]struct{}) bool {
	for dir := range dirs {
		if candidate == dir || strings.HasPrefix(candidate, dir+"/") {
			return true
		}
	}
	return false
}

func githubBlob(ctx context.Context, client *http.Client, api, sha string) ([]byte, error) {
	var payload struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	if err := githubJSON(ctx, client, api+"/git/blobs/"+sha, &payload); err != nil {
		return nil, err
	}
	if payload.Encoding != "base64" {
		return nil, ErrGitHubUnavailable
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(payload.Content, "\n", ""))
	if err != nil {
		return nil, ErrGitHubUnavailable
	}
	return decoded, nil
}

type githubObject struct {
	Type string `json:"type"`
	SHA  string `json:"sha"`
}

func githubRefSHAs(ctx context.Context, client *http.Client, api, ref string) ([]string, error) {
	if githubSHA.MatchString(ref) {
		var commit githubObject
		if err := githubJSON(ctx, client, api+"/git/commits/"+ref, &commit); errors.Is(err, errGitHubMissing) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}
		if commit.SHA != ref {
			return nil, ErrGitHubUnavailable
		}
		return []string{ref}, nil
	}
	refs := []string{ref}
	if !strings.HasPrefix(ref, "refs/heads/") && !strings.HasPrefix(ref, "refs/tags/") {
		refs = []string{"refs/heads/" + ref, "refs/tags/" + ref}
	}
	var shas []string
	for _, full := range refs {
		var result struct {
			Ref    string       `json:"ref"`
			Object githubObject `json:"object"`
		}
		if err := githubJSON(ctx, client, api+"/git/ref/"+escapeGitHubPath(strings.TrimPrefix(full, "refs/")), &result); errors.Is(err, errGitHubMissing) {
			continue
		} else if err != nil {
			return nil, err
		}
		if result.Ref != full {
			continue
		}
		obj := result.Object
		for depth := 0; obj.Type == "tag" && depth < 4 && githubSHA.MatchString(obj.SHA); depth++ {
			var tag struct {
				Object githubObject `json:"object"`
			}
			if err := githubJSON(ctx, client, api+"/git/tags/"+obj.SHA, &tag); err != nil {
				return nil, err
			}
			obj = tag.Object
		}
		if obj.Type == "commit" && githubSHA.MatchString(obj.SHA) {
			shas = append(shas, obj.SHA)
		}
	}
	return shas, nil
}

func githubSourceError(err error) error {
	if errors.Is(err, errGitHubMissing) {
		return ErrGitHubSource
	}
	return err
}

func githubJSON(ctx context.Context, client *http.Client, endpoint string, dst any) error {
	data, err := githubGET(ctx, client, endpoint, "application/vnd.github+json", 4<<20)
	if err != nil {
		return err
	}
	if json.Unmarshal(data, dst) != nil {
		return ErrGitHubUnavailable
	}
	return nil
}

func githubGET(ctx context.Context, client *http.Client, endpoint, accept string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, ErrInvalidSkill
	}
	req.Header.Set("Accept-Encoding", "identity")
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, ErrGitHubUnavailable
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusTooManyRequests || res.StatusCode == http.StatusForbidden && (res.Header.Get("X-RateLimit-Remaining") == "0" || res.Header.Get("Retry-After") != ""):
		return nil, ErrGitHubRateLimited
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusUnprocessableEntity || res.StatusCode == http.StatusConflict:
		return nil, errGitHubMissing
	case res.StatusCode != http.StatusOK:
		return nil, ErrGitHubUnavailable
	case res.Header.Get("Content-Encoding") != "" && res.Header.Get("Content-Encoding") != "identity":
		return nil, ErrGitHubUnavailable
	case res.ContentLength > limit:
		return nil, ErrImportTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, ErrGitHubUnavailable
	}
	if int64(len(data)) > limit {
		return nil, ErrImportTooLarge
	}
	return data, nil
}
