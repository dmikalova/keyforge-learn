package web

import (
	"context"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-learn/internal/rulings"
)

func TestEditFormMerges(t *testing.T) {
	t.Parallel()

	item := RulingItem{
		ID: "1bc3f288-f403-419d-b656-c29cf8afc1d5", Proposal: "new", Status: rulings.StatusDraft,
	}
	item.Latest.Note = "Fix the wording."

	for _, tc := range []struct {
		merges bool
		want   string
		not    string
	}{
		{true, `value="Fix the wording."`, "new judge approvals"},
		{false, "new judge approvals", `value="Fix the wording."`},
	} {
		var b strings.Builder
		if err := editForm(item, "", true, tc.merges).Render(context.Background(), &b); err != nil {
			t.Fatal(err)
		}

		html := b.String()
		if !strings.Contains(html, "<h2>Edit draft</h2>") || !strings.Contains(html, tc.want) ||
			strings.Contains(html, tc.not) {
			t.Errorf("merges %v: %s", tc.merges, html)
		}
	}
}

func TestEditFormSource(t *testing.T) {
	t.Parallel()

	item := RulingItem{ID: "f011897d-b766-403e-a680-94cc81185f37"}
	item.Latest.RawSource = "[https://x/34 Issue #34]"
	item.Latest.RuledOn = "2023-09-11"

	var b strings.Builder
	if err := editForm(item, "", true, false).Render(context.Background(), &b); err != nil {
		t.Fatal(err)
	}

	html := b.String()
	for _, want := range []string{
		`name="source" type="text" value="Issue #34 (https://x/34)"`,
		`name="date" type="date" value="2023-09-11"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("no %s in %s", want, html)
		}
	}
}

func TestEditLabel(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		proposal, status, want string
	}{
		{"new", rulings.StatusDraft, "Edit draft"},
		{"new", rulings.StatusInReview, "Edit draft"},
		{"new", rulings.StatusPublished, "Edit record"},
		{"edit", rulings.StatusInReview, "Edit record"},
		{"edit", rulings.StatusPublished, "Edit record"},
	} {
		r := RulingItem{Proposal: tc.proposal, Status: tc.status}
		if got := r.EditLabel(); got != tc.want {
			t.Errorf("%s %s = %q, want %q", tc.proposal, tc.status, got, tc.want)
		}
	}
}
