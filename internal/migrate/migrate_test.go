package migrate

import (
	"testing"
	"time"

	"github.com/earchibald/rein-migrate-from-op-obsidian/internal/opobsidian"
	reinv1 "github.com/earchibald/rein/gen/go/rein/v1"
)

func TestIssueMessageMapsStatusAndPriority(t *testing.T) {
	t.Parallel()

	message, err := issueMessage("rein", opobsidian.Issue{
		ID:         "RN-27",
		Title:      "Migration tool",
		Summary:    "Move the vault into rein state",
		Status:     "in-progress",
		Priority:   "high",
		Assignee:   "earchibald",
		Path:       "Projects/rein/ISSUES/RN-27.md",
		UpdatedAt:  time.Date(2026, 5, 2, 12, 0, 0, 0, time.UTC),
		CreatedAt:  time.Date(2026, 4, 30, 0, 0, 0, 0, time.UTC),
		ResolvedAt: time.Date(2026, 5, 3, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("issueMessage() error = %v", err)
	}

	if got, want := message.GetStatus(), reinv1.IssueStatus_ISSUE_STATUS_IN_PROGRESS; got != want {
		t.Fatalf("issueMessage() status = %v, want %v", got, want)
	}
	if got, want := message.GetPriority(), reinv1.IssuePriority_ISSUE_PRIORITY_HIGH; got != want {
		t.Fatalf("issueMessage() priority = %v, want %v", got, want)
	}
	if got, want := message.GetLabels()["resolved_at"], "2026-05-03T00:00:00Z"; got != want {
		t.Fatalf("issueMessage() resolved_at = %q, want %q", got, want)
	}
}

func TestProjectMessageHumanizesSlug(t *testing.T) {
	t.Parallel()

	message := projectMessage(opobsidian.Project{
		ID:         "just-for-agents",
		StatusPath: "Projects/just-for-agents/STATUS.md",
		UpdatedAt:  time.Date(2026, 5, 2, 12, 0, 0, 0, time.UTC),
	})
	if got, want := message.GetDisplayName(), "Just For Agents"; got != want {
		t.Fatalf("projectMessage() display name = %q, want %q", got, want)
	}
}
