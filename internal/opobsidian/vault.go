package opobsidian

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Vault struct {
	Root     string
	Projects []Project
}

type Project struct {
	ID         string
	Prefix     string
	RepoPath   string
	Tags       []string
	StatusPath string
	UpdatedAt  time.Time
	Issues     []Issue
}

type Issue struct {
	ID          string
	ProjectID   string
	Title       string
	Summary     string
	Status      string
	Priority    string
	Assignee    string
	Flow        string
	Complexity  string
	Tags        []string
	GitHubIssue string
	Path        string
	CreatedAt   time.Time
	ResolvedAt  time.Time
	UpdatedAt   time.Time
}

type noteFrontmatter struct {
	ID          string   `yaml:"id"`
	Project     string   `yaml:"project"`
	Prefix      string   `yaml:"prefix"`
	Title       string   `yaml:"title"`
	Type        string   `yaml:"type"`
	Status      string   `yaml:"status"`
	Priority    string   `yaml:"priority"`
	Assignee    string   `yaml:"assignee"`
	RepoPath    string   `yaml:"repo_path"`
	GitHubIssue string   `yaml:"github_issue"`
	Flow        string   `yaml:"flow"`
	Complexity  string   `yaml:"complexity"`
	Created     string   `yaml:"created"`
	Resolved    string   `yaml:"resolved"`
	Tags        []string `yaml:"tags"`
}

func Load(root string, selectedProjects []string) (*Vault, error) {
	if root == "" {
		return nil, errors.New("opobsidian: vault root is required")
	}

	root = filepath.Clean(root)
	projectsRoot := filepath.Join(root, "Projects")
	entries, err := os.ReadDir(projectsRoot)
	if err != nil {
		return nil, fmt.Errorf("opobsidian: read projects root: %w", err)
	}

	selected := make(map[string]struct{}, len(selectedProjects))
	for _, id := range selectedProjects {
		selected[id] = struct{}{}
	}

	vault := &Vault{Root: root}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), "_") {
			continue
		}
		if len(selected) > 0 {
			if _, ok := selected[entry.Name()]; !ok {
				continue
			}
		}

		project, err := loadProject(root, filepath.Join(projectsRoot, entry.Name()))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		vault.Projects = append(vault.Projects, project)
	}

	slices.SortFunc(vault.Projects, func(a, b Project) int {
		return strings.Compare(a.ID, b.ID)
	})

	return vault, nil
}

func loadProject(vaultRoot, projectDir string) (Project, error) {
	statusPath := filepath.Join(projectDir, "STATUS.md")
	meta, _, modTime, err := readNote(statusPath)
	if err != nil {
		return Project{}, err
	}
	if meta.Type != "project-status" {
		return Project{}, fmt.Errorf("opobsidian: %s is %q, want project-status", statusPath, meta.Type)
	}

	relStatusPath, err := filepath.Rel(vaultRoot, statusPath)
	if err != nil {
		return Project{}, fmt.Errorf("opobsidian: rel path for %s: %w", statusPath, err)
	}

	project := Project{
		ID:         firstNonEmpty(meta.Project, filepath.Base(projectDir)),
		Prefix:     meta.Prefix,
		RepoPath:   meta.RepoPath,
		Tags:       append([]string(nil), meta.Tags...),
		StatusPath: filepath.ToSlash(relStatusPath),
		UpdatedAt:  modTime.UTC(),
	}

	for _, noteDir := range []string{"ISSUES", "RESOLVED ISSUES"} {
		issues, err := loadIssues(vaultRoot, filepath.Join(projectDir, noteDir), project.ID)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return Project{}, err
		}
		project.Issues = append(project.Issues, issues...)
	}

	slices.SortFunc(project.Issues, func(a, b Issue) int {
		return strings.Compare(a.ID, b.ID)
	})

	return project, nil
}

func loadIssues(vaultRoot, dir, projectID string) ([]Issue, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	var issues []Issue
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".md" {
			continue
		}

		path := filepath.Join(dir, entry.Name())
		meta, body, modTime, err := readNote(path)
		if err != nil {
			return nil, err
		}
		if meta.Type != "issue" {
			continue
		}

		relPath, err := filepath.Rel(vaultRoot, path)
		if err != nil {
			return nil, fmt.Errorf("opobsidian: rel path for %s: %w", path, err)
		}

		createdAt, err := parseDate(meta.Created)
		if err != nil {
			return nil, fmt.Errorf("opobsidian: parse created for %s: %w", path, err)
		}
		resolvedAt, err := parseDate(meta.Resolved)
		if err != nil {
			return nil, fmt.Errorf("opobsidian: parse resolved for %s: %w", path, err)
		}

		issue := Issue{
			ID:          meta.ID,
			ProjectID:   firstNonEmpty(meta.Project, projectID),
			Title:       firstNonEmpty(meta.Title, extractHeadingTitle(body)),
			Summary:     extractSummary(body),
			Status:      meta.Status,
			Priority:    meta.Priority,
			Assignee:    meta.Assignee,
			Flow:        meta.Flow,
			Complexity:  meta.Complexity,
			Tags:        append([]string(nil), meta.Tags...),
			GitHubIssue: meta.GitHubIssue,
			Path:        filepath.ToSlash(relPath),
			CreatedAt:   createdAt,
			ResolvedAt:  resolvedAt,
			UpdatedAt:   modTime.UTC(),
		}
		if issue.ID == "" {
			return nil, fmt.Errorf("opobsidian: %s is missing frontmatter id", path)
		}
		if issue.Title == "" {
			return nil, fmt.Errorf("opobsidian: %s is missing title", path)
		}

		issues = append(issues, issue)
	}

	return issues, nil
}

func readNote(path string) (noteFrontmatter, string, time.Time, error) {
	stat, err := os.Stat(path)
	if err != nil {
		return noteFrontmatter{}, "", time.Time{}, err
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		return noteFrontmatter{}, "", time.Time{}, fmt.Errorf("opobsidian: read %s: %w", path, err)
	}

	meta, body, err := parseNote(string(raw))
	if err != nil {
		return noteFrontmatter{}, "", time.Time{}, fmt.Errorf("opobsidian: parse %s: %w", path, err)
	}

	return meta, body, stat.ModTime(), nil
}

func parseNote(raw string) (noteFrontmatter, string, error) {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	if !strings.HasPrefix(normalized, "---\n") {
		return noteFrontmatter{}, "", errors.New("missing YAML frontmatter")
	}

	parts := strings.SplitN(normalized, "\n---\n", 2)
	if len(parts) != 2 {
		return noteFrontmatter{}, "", errors.New("unterminated YAML frontmatter")
	}

	var meta noteFrontmatter
	if err := yaml.Unmarshal([]byte(strings.TrimPrefix(parts[0], "---\n")), &meta); err != nil {
		return noteFrontmatter{}, "", fmt.Errorf("decode frontmatter: %w", err)
	}

	return meta, parts[1], nil
}

func extractHeadingTitle(body string) string {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "# "))
		}
	}
	return ""
}

func extractSummary(body string) string {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "",
			strings.HasPrefix(line, "#"),
			strings.HasPrefix(line, "_"),
			strings.HasPrefix(line, "![["):
			continue
		case strings.HasPrefix(line, "- [ ] "):
			return strings.TrimSpace(strings.TrimPrefix(line, "- [ ] "))
		case strings.HasPrefix(line, "- [x] "):
			return strings.TrimSpace(strings.TrimPrefix(line, "- [x] "))
		case strings.HasPrefix(line, "- "):
			return strings.TrimSpace(strings.TrimPrefix(line, "- "))
		default:
			return line
		}
	}
	return ""
}

func parseDate(raw string) (time.Time, error) {
	if strings.TrimSpace(raw) == "" {
		return time.Time{}, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02"} {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return parsed.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("unsupported date %q", raw)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
