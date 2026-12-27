package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/wisborg/osmbase/fetch"
	"github.com/wisborg/output"
	"github.com/wisborg/output/table"

	"github.com/wisborg/course/reference"
)

var referenceTag = &cobra.Command{
	Use:   "tag",
	Short: "Sort the stored references by tags",
	Long: `tag keeps the tags references are sorted by, and says which reference has which.

A tag is created before any reference can have it, so a mistyped one is
refused instead of becoming a second tag beside the one meant. Tags are the
same whatever their case, spaces and punctuation: "Hill reps" is "hill-reps".

"course reference list --tag TAG" lists the references that have one.`,
}

var tagCreate = &cobra.Command{
	Use:   "create TAG",
	Short: "Create a tag",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		s, err := openReferences()
		if err != nil {
			return err
		}
		tag, err := s.CreateTag(args[0])
		if err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "created the tag %q\n", tag)
		return nil
	},
}

var tagDeleteYes bool

var tagDelete = &cobra.Command{
	Use:   "delete TAG",
	Short: "Delete a tag, taking it off the references that have it",
	Long: `Delete a tag, taking it off the references that have it.

If any have it, they are listed and you are asked first; --yes answers in
advance. The references themselves are kept.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		s, err := openReferences()
		if err != nil {
			return err
		}
		found, err := s.FindTags(args[0])
		if err != nil {
			return err
		}
		tag := found[0]
		tagged, err := s.Tagged(tag)
		if err != nil {
			return err
		}
		if len(tagged) > 0 && !tagDeleteYes {
			w := cmd.ErrOrStderr()
			fmt.Fprintf(w, "%s the tag %q:\n", plural(len(tagged), "reference has", "references have"), tag)
			for _, m := range tagged {
				fmt.Fprintf(w, "  %s\n", m.Name)
			}
			consent := fetch.Consent{In: cmd.InOrStdin(), Answerable: stdinAnswerable}
			switch consent.Ask(w, "Delete it, and take it off them? [y/N] ") {
			case fetch.Accepted:
			case fetch.Unattended:
				return errors.New("nothing is attached to answer, so the tag was not deleted; pass --yes to delete it without asking")
			case fetch.NoAnswer:
				fmt.Fprintln(w)
				return errors.New("no answer, so the tag was not deleted")
			default:
				fmt.Fprintln(w, "not deleted")
				return nil
			}
		}
		if _, err := s.DeleteTag(tag); err != nil {
			return err
		}
		from := ""
		if len(tagged) > 0 {
			from = ", and took it off " + plural(len(tagged), "reference", "references")
		}
		fmt.Fprintf(cmd.OutOrStdout(), "deleted the tag %q%s\n", tag, from)
		return nil
	},
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// taggedJSON is a tag and the names of the references that have it.
type taggedJSON struct {
	Name       string   `json:"name" yaml:"name"`
	References []string `json:"references" yaml:"references"`
}

var tagList = &cobra.Command{
	Use:   "list",
	Short: "List the tags, and how many references have each",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		s, err := openReferences()
		if err != nil {
			return err
		}
		tags, err := s.Tags()
		if err != nil {
			return err
		}
		if len(tags) == 0 && listFormat.Format == output.Text {
			fmt.Fprintf(cmd.OutOrStdout(), "no tags in %s; create one with \"course reference tag create TAG\"\n", s.Dir)
			return nil
		}
		all, err := s.List()
		if err != nil {
			return err
		}
		t := table.New(table.Column{Header: "tag"}, table.Column{Header: "references", Align: table.Right})
		data := []taggedJSON{}
		for _, tag := range tags {
			j := taggedJSON{Name: tag, References: []string{}}
			for _, m := range all {
				if m.HasTag(tag) {
					j.References = append(j.References, m.Name)
				}
			}
			t.MustAppend(tag, len(j.References))
			data = append(data, j)
		}
		return output.Document{Data: data, Table: t}.Write(cmd.OutOrStdout(), listFormat.Format)
	},
}

var tagAdd = &cobra.Command{
	Use:   "add REFERENCE TAG...",
	Short: "Give a reference tags that exist",
	Args:  cobra.MinimumNArgs(2),
	RunE:  func(cmd *cobra.Command, args []string) error { return retag(cmd, args, reference.Store.Tag) },
}

var tagRemove = &cobra.Command{
	Use:   "remove REFERENCE TAG...",
	Short: "Take tags off a reference, keeping both",
	Args:  cobra.MinimumNArgs(2),
	RunE:  func(cmd *cobra.Command, args []string) error { return retag(cmd, args, reference.Store.Untag) },
}

// retag changes the tags of the reference args[0] names, and says what they
// are afterwards.
func retag(cmd *cobra.Command, args []string, change func(reference.Store, string, ...string) (reference.Manifest, error)) error {
	s, err := openReferences()
	if err != nil {
		return err
	}
	m, err := change(s, args[0], args[1:]...)
	if err != nil {
		return err
	}
	if len(m.Tags) == 0 {
		fmt.Fprintf(cmd.OutOrStdout(), "%q now has no tags\n", m.Name)
		return nil
	}
	fmt.Fprintf(cmd.OutOrStdout(), "%q is now tagged %s\n", m.Name, strings.Join(m.Tags, ", "))
	return nil
}

func init() {
	tagDelete.Flags().BoolVar(&tagDeleteYes, "yes", false, "delete the tag without asking, even if references have it")
	tagList.Flags().Var(&listFormat, "format", "output format: text, csv, json or yaml")
	referenceTag.AddCommand(tagCreate, tagDelete, tagList, tagAdd, tagRemove)
	referenceCmd.AddCommand(referenceTag)
}
