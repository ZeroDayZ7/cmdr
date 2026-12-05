package tools

import (
	"testing"

	"github.com/spf13/cobra"
)

func TestFilesCombineCommandInstancesHaveIndependentFlagState(t *testing.T) {
	first := NewFilesCombineCmd()
	second := NewFilesCombineCmd()

	if err := first.Flags().Set("name", "first.txt"); err != nil {
		t.Fatal(err)
	}
	if err := first.Flags().Set("dir", "first-dir"); err != nil {
		t.Fatal(err)
	}
	if err := second.Flags().Set("name", "second.txt"); err != nil {
		t.Fatal(err)
	}

	assertToolsStringFlag(t, first, "name", "first.txt")
	assertToolsStringFlag(t, first, "dir", "first-dir")
	assertToolsStringFlag(t, second, "name", "second.txt")
	assertToolsStringFlag(t, second, "dir", "")
	assertToolsStringFlag(t, first, "extensions", "")
}

func TestFilesCombineDefaultNameIsPreserved(t *testing.T) {
	cmd := NewFilesCombineCmd()
	assertToolsStringFlag(t, cmd, "name", "combined.txt")
}

func TestRemoveCommentsAndAnnotateRegionsInstancesAreIndependent(t *testing.T) {
	firstRemove := NewRemoveCommentsCmd()
	secondRemove := NewRemoveCommentsCmd()
	if err := firstRemove.Flags().Set("file", "first.go"); err != nil {
		t.Fatal(err)
	}
	assertToolsStringFlag(t, firstRemove, "file", "first.go")
	assertToolsStringFlag(t, secondRemove, "file", "")

	firstRegions := NewAnnotateRegionsCmd()
	secondRegions := NewAnnotateRegionsCmd()
	if err := firstRegions.Flags().Set("directory", "first-dir"); err != nil {
		t.Fatal(err)
	}
	if err := firstRegions.Flags().Set("dry-run", "true"); err != nil {
		t.Fatal(err)
	}
	assertToolsStringFlag(t, firstRegions, "directory", "first-dir")
	assertToolsStringFlag(t, secondRegions, "directory", "")

	firstDryRun, err := firstRegions.Flags().GetBool("dry-run")
	if err != nil || !firstDryRun {
		t.Fatalf("first dry-run = %v, %v", firstDryRun, err)
	}
	secondDryRun, err := secondRegions.Flags().GetBool("dry-run")
	if err != nil || secondDryRun {
		t.Fatalf("second dry-run = %v, %v", secondDryRun, err)
	}
}

func assertToolsStringFlag(t *testing.T, cmd *cobra.Command, name, want string) {
	t.Helper()
	got, err := cmd.Flags().GetString(name)
	if err != nil || got != want {
		t.Fatalf("flag %s = %q, %v; want %q", name, got, err, want)
	}
}
