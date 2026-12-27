package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// Tags are created, given, filtered by and deleted from the command line;
// one that references have is deleted only on a yes.
func TestReferenceTagCommands(t *testing.T) {
	defer func(f func() bool) { stdinAnswerable = f }(stdinAnswerable)
	answerable := false
	stdinAnswerable = func() bool { return answerable }
	for _, c := range []*cobra.Command{referenceAdd, referenceList, referenceShow, tagList, tagDelete} {
		resetFlags(t, c)
	}
	t.Cleanup(func() { referencesDir = ""; root.SetIn(nil) })

	dir := t.TempDir()
	refs := filepath.Join(dir, "refs")
	course := filepath.Join(dir, "usual.gpx")
	writeLine(t, course, 10, 20, 0.0002, 60)
	do := func(args ...string) (string, error) {
		t.Helper()
		for _, c := range []*cobra.Command{referenceAdd, referenceList, tagDelete} {
			resetNow(c)
		}
		return run(t, append([]string{"reference", "--references", refs}, args...)...)
	}
	says := func(want string, args ...string) {
		t.Helper()
		if out, err := do(args...); err != nil || !strings.Contains(out, want) {
			t.Errorf("%q: %v, no %q in:\n%s", args, err, want, out)
		}
	}
	refuses := func(want string, args ...string) {
		t.Helper()
		if out, err := do(args...); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want an error with %q\n%s", args, err, want, out)
		}
	}

	says("no tags", "tag", "list")
	refuses("no tag called", "add", "Loop", course, "--tag", "parkrun")
	says("no references in", "list")
	says(`created the tag "parkrun"`, "tag", "create", "parkrun")
	says("no references tagged parkrun", "list", "--tag", "parkrun")
	says("stored", "add", "Loop", course, "--tag", "Parkrun")
	says("stored", "add", "Other", course)
	says("tags     parkrun", "show", "Loop")
	refuses("there are: parkrun", "tag", "add", "Other", "parkun")
	refuses("no tag called", "list", "--tag", "parkun")
	if out, err := do("list", "--tag", "parkrun"); err != nil || !strings.Contains(out, "Loop") || strings.Contains(out, "Other") {
		t.Errorf("list --tag: %v\n%s", err, out)
	}
	says(`"Other" is now tagged parkrun`, "tag", "add", "Other", "parkrun")
	says(`"Other" now has no tags`, "tag", "remove", "Other", "parkrun")
	says(`"references":`, "tag", "list", "--format", "json")
	resetNow(tagList)

	refuses("pass --yes", "tag", "delete", "parkrun")
	answerable = true
	root.SetIn(strings.NewReader("n\n"))
	says("not deleted", "tag", "delete", "parkrun")
	root.SetIn(strings.NewReader(""))
	refuses("no answer", "tag", "delete", "parkrun")
	says("tags     parkrun", "show", "Loop")
	root.SetIn(strings.NewReader("y\n"))
	says("took it off 1 reference\n", "tag", "delete", "parkrun")
	if out, err := do("show", "Loop"); err != nil || strings.Contains(out, "tags") {
		t.Errorf("after its tag was deleted: %v\n%s", err, out)
	}

	// Nothing to ask where no reference has the tag, or with --yes.
	answerable = false
	do("tag", "create", "spare")
	says("deleted the tag \"spare\"\n", "tag", "delete", "spare")
	do("tag", "create", "spare")
	do("tag", "add", "Loop", "spare")
	says("took it off 1 reference", "tag", "delete", "spare", "--yes")
}
