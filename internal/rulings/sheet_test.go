package rulings

import (
	"slices"
	"strings"
	"testing"
)

const sheet = "Commentary\tCard\tJudge Review\tEditor Review\tUpload Approved\tUploaded\tComments\n" +
	"Anger readies.\tAnger\tDS\tcmd\tTRUE\tY\tBPP Issue 2\n" +
	"If Bumpsy fights, \"nothing\" happens.\tAemberlution, \tNo Review Needed\t\tFALSE\t\tBPP Issue 9  \n" +
	" \n" +
	"\tBumpsy\t\t\tFALSE\t\tA note only\n"

func TestFromSheet(t *testing.T) {
	ims, st, err := FromSheet(
		strings.NewReader(sheet),
		testMatcher(),
		map[int]Origin{
			9: {Title: "Bad Penny Press: Issue #9", URL: "https://x/9", Text: "Q: Bumpsy?"},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if st.Rows != 4 || st.Uploaded != 1 || st.Empty != 2 || len(ims) != 1 {
		t.Fatalf("stats %+v, %d rulings", st, len(ims))
	}

	im := ims[0]
	if im.ImportKey != "sheet:3" || im.Kind != KindCommentary ||
		im.Authority != AuthorityCommunity ||
		im.Status != StatusDraft ||
		im.Change != ChangeNew {
		t.Errorf("ruling = %+v", im)
	}

	if im.Revision.Answer != `If Bumpsy fights, "nothing" happens.` || im.Revision.Question != "" ||
		im.Revision.AAType != "Commentary" || im.Revision.AAPages != "•Aemberlution•" {
		t.Errorf("revision = %+v", im.Revision)
	}

	if !slices.Equal(im.Revision.Cards, []string{"aemberlution", "bumpsy"}) {
		t.Errorf("cards = %v", im.Revision.Cards)
	}

	if im.Note != "From the unofficial rulings sheet. Judge review: No Review Needed. "+
		"Upload approved: FALSE. Comments: BPP Issue 9." {
		t.Errorf("note = %q", im.Note)
	}

	if im.Origin.Title != "Bad Penny Press: Issue #9" || im.Origin.Text != "Q: Bumpsy?" {
		t.Errorf("origin = %+v", im.Origin)
	}
}
