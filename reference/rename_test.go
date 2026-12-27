package reference

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A renamed reference is the same one under another name: the old name is
// free again, unless kept as an alias, and another's name is refused.
func TestRename(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "references")}
	path := writeCourse(t, t.TempDir(), "run.gpx", 101)
	if _, err := s.Add("Old Loop", path, []string{"usual", "park"}, &Crop{FromM: 100}, "a note"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Add("Other", path, []string{"another"}, nil, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateTag("weekly"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Tag("Old Loop", "weekly"); err != nil {
		t.Fatal(err)
	}

	for _, to := range []string{"other", "Another", "!!"} {
		if _, _, err := s.Rename("Old Loop", to, false); err == nil {
			t.Errorf("renamed to %q", to)
		}
	}
	if _, _, err := s.Rename("nothing", "New", false); err == nil {
		t.Error("renamed a reference that is not there")
	}

	// By an alias, to another of its own aliases, which is then its name.
	was, is, err := s.Rename("usual", "Park", false)
	if err != nil || was.Name != "Old Loop" || is.Name != "Park" {
		t.Fatalf("renamed %q to %q, %v", was.Name, is.Name, err)
	}
	m, err := s.Find("park")
	if err != nil || !slices.Equal(m.Aliases, []string{"usual"}) || !m.HasTag("weekly") || m.Note != "a note" || m.Crop == nil || m.Summary == nil {
		t.Errorf("after renaming: %+v, %v", m, err)
	}
	if c, err := m.Course(); err != nil || len(c.Points) == 0 {
		t.Errorf("its course: %v", err)
	}
	if _, err := s.Find("Old Loop"); err == nil {
		t.Error("the old name still finds it")
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "old-loop")); !os.IsNotExist(err) {
		t.Errorf("the old directory: %v", err)
	}

	// Only its case, in the same directory; the old name still finds it, so
	// there is nothing to keep.
	if _, is, err = s.Rename("Park", "PARK", true); err != nil || is.Name != "PARK" || strings.Join(is.Aliases, ",") != "usual" {
		t.Errorf("changing case: %+v, %v", is, err)
	}
	if _, _, err = s.Rename("PARK", "River", true); err != nil {
		t.Fatal(err)
	}
	if m, err := s.Find("park"); err != nil || m.Name != "River" {
		t.Errorf("the name kept as an alias finds %q, %v", m.Name, err)
	}
	if all, _ := s.List(); names(all) != "Other,River" {
		t.Errorf("the store holds %s", names(all))
	}
}
