package rulings

import (
	"context"
	"testing"
)

// TestOriginSource checks that a ruling without a source names the Bad Penny
// Press issue that it came from, and that its own source wins.
func TestOriginSource(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	bpp := Origin{Title: "Bad Penny Press: Issue #12", URL: "https://example.com/bpp/12"}

	fromIssue := imported("aa-commentary:1", "From the issue.")
	fromIssue.Origin = bpp

	own := imported("aa-commentary:2", "Own source.")
	own.Origin = bpp
	own.Revision.AASource = "Rulebook"

	if _, err := s.Import(ctx, []Imported{fromIssue, own}); err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		"aa-commentary:1": "[https://example.com/bpp/12 Bad Penny Press: Issue #12]",
		"aa-commentary:2": "Rulebook",
	}

	list, err := s.List(ctx, Filter{})
	if err != nil {
		t.Fatal(err)
	}

	pub, err := s.Published(ctx)
	if err != nil {
		t.Fatal(err)
	}

	for _, rs := range [][]Ruling{list, pub} {
		for i := range rs {
			if got := rs[i].Latest.AASource; got != want[rs[i].ImportKey] {
				t.Errorf("%s: source %q", rs[i].ImportKey, got)
			}
		}
	}
}
