package reference

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// tagsFile is the tags there are, beside the references' directories. A tag
// is listed here before any reference can have it, so that one mistyped is
// refused rather than becoming a second tag meant to be the first.
const tagsFile = "tags.json"

// sameTag reports whether two names are one tag: alike but for case, spaces
// and punctuation, since "Hill reps" beside "hill-reps" is the mistake that
// creating tags first is there to prevent.
func sameTag(a, b string) bool { return Slug(a) == Slug(b) }

// HasTag reports whether the reference has the tag.
func (m Manifest) HasTag(tag string) bool {
	return slices.ContainsFunc(m.Tags, func(t string) bool { return sameTag(t, tag) })
}

// Tags is every tag there is, by name, whether or not a reference has it.
func (s Store) Tags() ([]string, error) {
	path := filepath.Join(s.Dir, tagsFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var tags []string
	if err := json.Unmarshal(data, &tags); err != nil {
		return nil, fmt.Errorf("the tags in %s: %w", path, err)
	}
	return tags, nil
}

// FindTags is each of the tags named, as it was created, or an error if
// there is no such tag. One named twice is there once.
func (s Store) FindTags(names ...string) ([]string, error) {
	if len(names) == 0 {
		return nil, nil
	}
	tags, err := s.Tags()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, name := range names {
		i := slices.IndexFunc(tags, func(t string) bool { return sameTag(t, name) })
		if i < 0 {
			if len(tags) == 0 {
				return nil, fmt.Errorf("no tag called %q; none have been created", name)
			}
			return nil, fmt.Errorf("no tag called %q; there are: %s", name, strings.Join(tags, ", "))
		}
		if !slices.Contains(out, tags[i]) {
			out = append(out, tags[i])
		}
	}
	return out, nil
}

// CreateTag makes a tag references can then be given.
func (s Store) CreateTag(name string) (string, error) {
	name = strings.TrimSpace(name)
	if Slug(name) == "" {
		return "", fmt.Errorf("%q cannot be a tag; use letters or digits", name)
	}
	tags, err := s.Tags()
	if err != nil {
		return "", err
	}
	for _, t := range tags {
		if sameTag(t, name) {
			return "", fmt.Errorf("there is already a tag %q", t)
		}
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return "", err
	}
	return name, s.writeTags(append(tags, name))
}

// DeleteTag deletes a tag, taking it off every reference that has it, and
// returns the tag as it was created. The tag itself goes last: stopped
// halfway, it is still there to be deleted again.
func (s Store) DeleteTag(name string) (string, error) {
	found, err := s.FindTags(name)
	if err != nil {
		return "", err
	}
	tag := found[0]
	tagged, err := s.Tagged(tag)
	if err != nil {
		return "", err
	}
	for _, m := range tagged {
		if err := m.untag(tag); err != nil {
			return "", err
		}
	}
	tags, err := s.Tags()
	if err != nil {
		return "", err
	}
	return tag, s.writeTags(slices.DeleteFunc(tags, func(t string) bool { return sameTag(t, tag) }))
}

// Tagged is the references that have every one of the tags, by name; with
// no tags, all of them. A tag that does not exist is an error, not a tag no
// reference has.
func (s Store) Tagged(tags ...string) ([]Manifest, error) {
	tags, err := s.FindTags(tags...)
	if err != nil {
		return nil, err
	}
	all, err := s.List()
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(m Manifest) bool {
		return slices.ContainsFunc(tags, func(t string) bool { return !m.HasTag(t) })
	}), nil
}

// Tag gives the reference called name the tags, which must exist; one it
// already has is left as it is. It gives all of them or, on an error, none.
func (s Store) Tag(name string, tags ...string) (Manifest, error) {
	m, err := s.Find(name)
	if err != nil {
		return Manifest{}, err
	}
	if tags, err = s.FindTags(tags...); err != nil {
		return Manifest{}, err
	}
	for _, t := range tags {
		if !m.HasTag(t) {
			m.Tags = append(m.Tags, t)
		}
	}
	sortTags(m.Tags)
	return m, m.write()
}

// Untag takes the tags, which must exist, off the reference called name; one
// it does not have is passed over.
func (s Store) Untag(name string, tags ...string) (Manifest, error) {
	m, err := s.Find(name)
	if err != nil {
		return Manifest{}, err
	}
	if tags, err = s.FindTags(tags...); err != nil {
		return Manifest{}, err
	}
	return m, m.untag(tags...)
}

func (m *Manifest) untag(tags ...string) error {
	m.Tags = slices.DeleteFunc(m.Tags, func(has string) bool {
		return slices.ContainsFunc(tags, func(t string) bool { return sameTag(has, t) })
	})
	return m.write()
}

func (s Store) writeTags(tags []string) error {
	sortTags(tags)
	return writeJSON(filepath.Join(s.Dir, tagsFile), tags)
}

func sortTags(tags []string) {
	sort.Slice(tags, func(i, j int) bool { return strings.ToLower(tags[i]) < strings.ToLower(tags[j]) })
}
