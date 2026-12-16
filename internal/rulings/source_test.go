package rulings

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestSetDate(t *testing.T) {
	t.Parallel()

	day := time.Date(2019, 1, 19, 0, 0, 0, 0, time.UTC)

	for _, tc := range []struct {
		name    string
		from    Content
		day     string
		raw     string
		ruledOn string
		err     error
	}{
		{"same day keeps the raw date", Content{RuledOn: &day, DateRaw: "1/19/2019"}, "2019-01-19",
			"1/19/2019", "2019-01-19", nil},
		{"new day", Content{RuledOn: &day, DateRaw: "1/19/2019"}, "2023-09-11", "09-11-2023",
			"2023-09-11", nil},
		{"clear", Content{RuledOn: &day, DateRaw: "1/19/2019"}, "", "", "", nil},
		{"unread raw date stays", Content{DateRaw: "Spring 2019"}, "", "Spring 2019", "", nil},
		{"bad day", Content{}, "9/11/23", "", "", ErrNotValid},
	} {
		c := tc.from

		err := c.SetDate(tc.day)
		if !errors.Is(err, tc.err) {
			t.Fatalf("%s: %v", tc.name, err)
		}

		got := ""
		if c.RuledOn != nil {
			got = c.RuledOn.Format(time.DateOnly)
		}

		if c.DateRaw != tc.raw || got != tc.ruledOn {
			t.Errorf("%s: %q %q", tc.name, c.DateRaw, got)
		}
	}
}

func TestReviseSource(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	j := Reviewer{ID: "j1", Name: "Judge One", Judge: true}

	id, err := s.Create(ctx, Proposed{
		Kind: KindCommentary, Answer: "C.", Source: "[https://x/1 One]", Date: "2023-09-11",
	}, j)
	if err != nil {
		t.Fatal(err)
	}

	r, _, err := s.Get(ctx, id)
	if err != nil || r.Latest.AASource != "[https://x/1 One]" || r.Latest.DateRaw != "09-11-2023" ||
		r.Latest.RuledOn == nil {
		t.Fatalf("created %+v, %v", r.Latest, err)
	}

	bad := "soon"
	if err := s.Revise(
		ctx,
		id,
		1,
		j,
		Wording{Answer: "C.", Date: &bad},
	); !errors.Is(
		err,
		ErrNotValid,
	) {
		t.Errorf("a bad date: %v", err)
	}

	source, day := "[https://x/1 One] • [https://x/2 Two]", "2023-09-11"
	if err := s.Revise(
		ctx,
		id,
		1,
		j,
		Wording{Answer: "C.", Source: &source, Date: &day},
	); err != nil {
		t.Fatalf("a source edit: %v", err)
	}

	r, _, err = s.Get(ctx, id)
	if err != nil || r.Latest.Number != 2 || r.Latest.AASource != source ||
		r.Latest.DateRaw != "09-11-2023" {
		t.Errorf("after the edit %+v, %v", r.Latest, err)
	}
}
