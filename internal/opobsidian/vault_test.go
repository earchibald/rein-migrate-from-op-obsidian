package opobsidian

import "testing"

func TestParseNoteExtractsFrontmatterAndBody(t *testing.T) {
	t.Parallel()

	meta, body, err := parseNote(`---
id: RN-27
project: rein
title: Migration tool
type: issue
status: in-progress
priority: med
created: 2026-04-30
---
# Migration tool

## Scope

- [ ] migrate the vault
`)
	if err != nil {
		t.Fatalf("parseNote() error = %v", err)
	}

	if meta.ID != "RN-27" || meta.Project != "rein" || meta.Title != "Migration tool" {
		t.Fatalf("parseNote() meta = %+v", meta)
	}
	if got, want := extractSummary(body), "migrate the vault"; got != want {
		t.Fatalf("extractSummary() = %q, want %q", got, want)
	}
}

func TestParseDateAcceptsISODate(t *testing.T) {
	t.Parallel()

	parsed, err := parseDate("2026-04-30")
	if err != nil {
		t.Fatalf("parseDate() error = %v", err)
	}
	if got, want := parsed.Format("2006-01-02"), "2026-04-30"; got != want {
		t.Fatalf("parseDate() = %q, want %q", got, want)
	}
}
