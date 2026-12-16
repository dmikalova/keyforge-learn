package web

import (
	"context"
	"strings"
	"testing"
)

func TestEditFormMerges(t *testing.T) {
	t.Parallel()

	item := RulingItem{ID: "1bc3f288-f403-419d-b656-c29cf8afc1d5"}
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
