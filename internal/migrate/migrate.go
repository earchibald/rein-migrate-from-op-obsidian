package migrate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/earchibald/rein-migrate-from-op-obsidian/internal/opobsidian"
	reinv1 "github.com/earchibald/rein/gen/go/rein/v1"
	reininstance "github.com/earchibald/rein/instance"
	reinsqlite "github.com/earchibald/rein/sqlite"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Options struct {
	VaultRoot string
	StateHome string
	Instance  string
	Projects  []string
	Reset     bool
	DryRun    bool
}

type Summary struct {
	Layout       reininstance.Layout
	ProjectCount int
	IssueCount   int
	ManifestPath string
}

type manifest struct {
	SourceVault  string            `json:"source_vault"`
	Instance     string            `json:"instance"`
	ImportedAt   time.Time         `json:"imported_at"`
	ProjectCount int               `json:"project_count"`
	IssueCount   int               `json:"issue_count"`
	DiscardAfter bool              `json:"discard_after_success"`
	Selected     []string          `json:"selected_projects,omitempty"`
	Projects     []manifestProject `json:"projects"`
}

type manifestProject struct {
	ID         string `json:"id"`
	StatusPath string `json:"status_path"`
	IssueCount int    `json:"issue_count"`
}

func Run(ctx context.Context, options Options) (Summary, error) {
	if strings.TrimSpace(options.Instance) == "" {
		options.Instance = reininstance.DefaultName
	}

	vault, err := opobsidian.Load(options.VaultRoot, options.Projects)
	if err != nil {
		return Summary{}, err
	}

	layout, err := resolveLayout(options)
	if err != nil {
		return Summary{}, err
	}

	summary := Summary{
		Layout:       layout,
		ProjectCount: len(vault.Projects),
		IssueCount:   countIssues(vault.Projects),
		ManifestPath: filepath.Join(layout.RootDir, "imports", "op-obsidian-manifest.json"),
	}
	if options.DryRun {
		return summary, nil
	}

	if err := prepareTarget(layout, options.Reset); err != nil {
		return Summary{}, err
	}

	store, err := reinsqlite.OpenAndMigrate(ctx, reinsqlite.Config{Path: layout.DatabasePath})
	if err != nil {
		return Summary{}, fmt.Errorf("open target store: %w", err)
	}
	defer store.Close()

	for _, project := range vault.Projects {
		message := projectMessage(project)
		if err := storeProto(ctx, store, reinsqlite.ProjectKind, message.GetId(), message); err != nil {
			return Summary{}, fmt.Errorf("store project %s: %w", project.ID, err)
		}
		for _, issue := range project.Issues {
			message, err := issueMessage(project.ID, issue)
			if err != nil {
				return Summary{}, fmt.Errorf("map issue %s: %w", issue.ID, err)
			}
			if err := storeProto(ctx, store, reinsqlite.IssueKind, message.GetId(), message); err != nil {
				return Summary{}, fmt.Errorf("store issue %s: %w", issue.ID, err)
			}
		}
	}

	if err := writeManifest(summary.ManifestPath, manifest{
		SourceVault:  filepath.Clean(options.VaultRoot),
		Instance:     layout.Name,
		ImportedAt:   time.Now().UTC(),
		ProjectCount: summary.ProjectCount,
		IssueCount:   summary.IssueCount,
		DiscardAfter: true,
		Selected:     append([]string(nil), options.Projects...),
		Projects:     manifestProjects(vault.Projects),
	}); err != nil {
		return Summary{}, err
	}

	return summary, nil
}

func resolveLayout(options Options) (reininstance.Layout, error) {
	if options.StateHome != "" {
		return reininstance.NewLayout(options.Instance, options.StateHome)
	}
	return reininstance.Resolve(reininstance.ResolveOptions{Name: options.Instance})
}

func prepareTarget(layout reininstance.Layout, reset bool) error {
	if err := layout.Validate(); err != nil {
		return err
	}

	entries, err := os.ReadDir(layout.RootDir)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return fmt.Errorf("inspect target root: %w", err)
	case len(entries) > 0 && !reset:
		return fmt.Errorf("target %s already exists; rerun with --reset to discard and retry", layout.RootDir)
	case reset:
		if err := os.RemoveAll(layout.RootDir); err != nil {
			return fmt.Errorf("reset target root: %w", err)
		}
	}

	if err := layout.EnsureRootDir(); err != nil {
		return fmt.Errorf("create target root: %w", err)
	}
	return nil
}

func storeProto(ctx context.Context, store *reinsqlite.Store, kind reinsqlite.EntityKind, id string, message proto.Message) error {
	payload, err := protojson.Marshal(message)
	if err != nil {
		return err
	}
	_, err = store.Create(ctx, kind, id, payload)
	return err
}

func projectMessage(project opobsidian.Project) *reinv1.Project {
	labels := map[string]string{
		"source":     "op-obsidian",
		"vault_path": project.StatusPath,
	}
	if project.Prefix != "" {
		labels["prefix"] = project.Prefix
	}
	if project.RepoPath != "" {
		labels["repo_path"] = project.RepoPath
	}
	if len(project.Tags) > 0 {
		labels["tags"] = strings.Join(project.Tags, ",")
	}

	return &reinv1.Project{
		Id:          project.ID,
		Slug:        project.ID,
		DisplayName: humanizeSlug(project.ID),
		Summary:     project.RepoPath,
		Status:      reinv1.ProjectStatus_PROJECT_STATUS_ACTIVE,
		CreatedTime: timestampOrNil(project.UpdatedAt),
		UpdatedTime: timestampOrNil(project.UpdatedAt),
		Labels:      labels,
	}
}

func issueMessage(projectID string, issue opobsidian.Issue) (*reinv1.Issue, error) {
	status, err := issueStatus(issue.Status)
	if err != nil {
		return nil, err
	}
	priority, err := issuePriority(issue.Priority)
	if err != nil {
		return nil, err
	}

	labels := map[string]string{
		"source":     "op-obsidian",
		"vault_path": issue.Path,
	}
	if issue.GitHubIssue != "" {
		labels["github_issue"] = issue.GitHubIssue
	}
	if issue.Flow != "" {
		labels["flow"] = issue.Flow
	}
	if issue.Complexity != "" {
		labels["complexity"] = issue.Complexity
	}
	if len(issue.Tags) > 0 {
		labels["tags"] = strings.Join(issue.Tags, ",")
	}
	if !issue.ResolvedAt.IsZero() {
		labels["resolved_at"] = issue.ResolvedAt.Format(time.RFC3339)
	}

	createdAt := issue.CreatedAt
	if createdAt.IsZero() {
		createdAt = issue.UpdatedAt
	}

	return &reinv1.Issue{
		Id:          issue.ID,
		ProjectId:   projectID,
		Title:       issue.Title,
		Summary:     issue.Summary,
		Status:      status,
		Priority:    priority,
		Assignee:    issue.Assignee,
		CreatedTime: timestampOrNil(createdAt),
		UpdatedTime: timestampOrNil(issue.UpdatedAt),
		Labels:      labels,
	}, nil
}

func issueStatus(raw string) (reinv1.IssueStatus, error) {
	switch strings.TrimSpace(raw) {
	case "", "open":
		return reinv1.IssueStatus_ISSUE_STATUS_OPEN, nil
	case "in-progress":
		return reinv1.IssueStatus_ISSUE_STATUS_IN_PROGRESS, nil
	case "blocked":
		return reinv1.IssueStatus_ISSUE_STATUS_BLOCKED, nil
	case "resolved":
		return reinv1.IssueStatus_ISSUE_STATUS_RESOLVED, nil
	case "wontfix":
		return reinv1.IssueStatus_ISSUE_STATUS_CANCELED, nil
	default:
		return reinv1.IssueStatus_ISSUE_STATUS_UNSPECIFIED, fmt.Errorf("unsupported issue status %q", raw)
	}
}

func issuePriority(raw string) (reinv1.IssuePriority, error) {
	switch strings.TrimSpace(raw) {
	case "", "med", "medium":
		return reinv1.IssuePriority_ISSUE_PRIORITY_MEDIUM, nil
	case "low":
		return reinv1.IssuePriority_ISSUE_PRIORITY_LOW, nil
	case "high":
		return reinv1.IssuePriority_ISSUE_PRIORITY_HIGH, nil
	default:
		return reinv1.IssuePriority_ISSUE_PRIORITY_UNSPECIFIED, fmt.Errorf("unsupported issue priority %q", raw)
	}
}

func timestampOrNil(value time.Time) *timestamppb.Timestamp {
	if value.IsZero() {
		return nil
	}
	return timestamppb.New(value.UTC())
}

func humanizeSlug(slug string) string {
	parts := strings.FieldsFunc(slug, func(r rune) bool {
		return r == '-' || r == '_'
	})
	for i, part := range parts {
		if part == "" {
			continue
		}
		parts[i] = strings.ToUpper(part[:1]) + part[1:]
	}
	if len(parts) == 0 {
		return slug
	}
	return strings.Join(parts, " ")
}

func writeManifest(path string, manifest manifest) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create manifest dir: %w", err)
	}
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("encode manifest: %w", err)
	}
	if err := os.WriteFile(path, append(raw, '\n'), 0o644); err != nil {
		return fmt.Errorf("write manifest: %w", err)
	}
	return nil
}

func manifestProjects(projects []opobsidian.Project) []manifestProject {
	result := make([]manifestProject, 0, len(projects))
	for _, project := range projects {
		result = append(result, manifestProject{
			ID:         project.ID,
			StatusPath: project.StatusPath,
			IssueCount: len(project.Issues),
		})
	}
	return result
}

func countIssues(projects []opobsidian.Project) int {
	total := 0
	for _, project := range projects {
		total += len(project.Issues)
	}
	return total
}
