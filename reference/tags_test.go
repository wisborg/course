package reference

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func names(ms []Manifest) string {
	var out []string
	for _, m := range ms {
		out = append(out, m.Name)
	}
	return strings.Join(out, ",")
}

// A tag exists before a reference has it, is one tag however it is written,
// picks out the references that have it, and deleted is off all of them.
func TestTags(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "references")}
	if tags, err := s.Tags(); err != nil || len(tags) != 0 {
		t.Fatalf("a store not made yet has tags %v, %v", tags, err)
	}
	for _, tag := range []string{"Hill reps", " parkrun ", "unused"} {
		if _, err := s.CreateTag(tag); err != nil {
			t.Fatal(err)
		}
	}
	for _, tag := range []string{"hill-reps", "PARKRUN", "!!", ""} {
		if _, err := s.CreateTag(tag); err == nil {
			t.Errorf("created the tag %q", tag)
		}
	}
	if tags, _ := s.Tags(); !slices.Equal(tags, []string{"Hill reps", "parkrun", "unused"}) {
		t.Errorf("tags %q", tags)
	}

	path := writeCourse(t, t.TempDir(), "run.gpx", 101)
	for _, name := range []string{"A", "B", "C"} {
		if _, err := s.Add(name, path, nil, nil, "a note"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Tag("A", "parkrun", "parkun"); err == nil || !strings.Contains(err.Error(), `"parkun"`) {
		t.Errorf("a tag that does not exist: %v", err)
	}
	if m, _ := s.Find("A"); len(m.Tags) != 0 {
		t.Errorf("a refused tagging gave it %q", m.Tags)
	}
	if m, err := s.Tag("a", "Parkrun", "hill REPS", "parkrun"); err != nil || !slices.Equal(m.Tags, []string{"Hill reps", "parkrun"}) {
		t.Errorf("tagged %q, %v", m.Tags, err)
	}
	if _, err := s.Tag("B", "parkrun"); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		tags []string
		want string
	}{
		{nil, "A,B,C"}, {[]string{"parkrun"}, "A,B"}, {[]string{"PARKRUN", "hill reps"}, "A"}, {[]string{"unused"}, ""},
	} {
		if got, err := s.Tagged(c.tags...); err != nil || names(got) != c.want {
			t.Errorf("Tagged(%q) = %s, %v; want %s", c.tags, names(got), err, c.want)
		}
	}
	if _, err := s.Tagged("nothing"); err == nil {
		t.Error("filtered by a tag that does not exist")
	}

	if m, err := s.Untag("A", "hill reps", "unused"); err != nil || !slices.Equal(m.Tags, []string{"parkrun"}) {
		t.Errorf("untagged leaves %q, %v", m.Tags, err)
	}
	if tag, err := s.DeleteTag("ParkRun"); err != nil || tag != "parkrun" {
		t.Fatalf("deleted %q, %v", tag, err)
	}
	all, err := s.List()
	if err != nil || names(all) != "A,B,C" {
		t.Fatalf("after deleting a tag: %s, %v", names(all), err)
	}
	for _, m := range all {
		if len(m.Tags) != 0 || m.Note != "a note" || m.Summary == nil {
			t.Errorf("after deleting its tag: %+v", m)
		}
	}
	if _, err := s.DeleteTag("parkrun"); err == nil {
		t.Error("deleted a tag twice")
	}
}
