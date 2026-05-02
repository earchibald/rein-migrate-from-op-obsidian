package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/earchibald/rein-migrate-from-op-obsidian/internal/migrate"
	reininstance "github.com/earchibald/rein/instance"
)

type projectList []string

func (p *projectList) String() string {
	return fmt.Sprintf("%v", []string(*p))
}

func (p *projectList) Set(value string) error {
	*p = append(*p, value)
	return nil
}

func main() {
	var (
		vaultRoot  string
		stateHome  string
		instance   string
		reset      bool
		dryRun     bool
		projectIDs projectList
	)

	flag.StringVar(&vaultRoot, "vault", "", "Path to the Obsidian vault root")
	flag.StringVar(&stateHome, "state-home", "", "Override XDG state home for the target rein instance")
	flag.StringVar(&instance, "instance", reininstance.DefaultName, "Target rein instance name")
	flag.BoolVar(&reset, "reset", false, "Delete any existing target instance state before importing")
	flag.BoolVar(&dryRun, "dry-run", false, "Read the vault and report what would be imported without writing files")
	flag.Var(&projectIDs, "project", "Project slug to import (repeatable)")
	flag.Parse()

	if vaultRoot == "" {
		fmt.Fprintln(os.Stderr, "error: --vault is required")
		os.Exit(2)
	}

	summary, err := migrate.Run(context.Background(), migrate.Options{
		VaultRoot: vaultRoot,
		StateHome: stateHome,
		Instance:  instance,
		Projects:  projectIDs,
		Reset:     reset,
		DryRun:    dryRun,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	action := "migrated"
	if dryRun {
		action = "would migrate"
	}

	fmt.Printf(
		"%s %d projects and %d issues into %s\nmanifest: %s\n",
		action,
		summary.ProjectCount,
		summary.IssueCount,
		summary.Layout.RootDir,
		summary.ManifestPath,
	)
}
