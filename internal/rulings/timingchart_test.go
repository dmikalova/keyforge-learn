package rulings

import (
	"os"
	"strings"
	"testing"
)

func TestTimingChartWikitext(t *testing.T) {
	rb, err := os.ReadFile("../content/rulebook.md")
	if err != nil {
		t.Fatal(err)
	}

	got, err := TimingChartWikitext(string(rb))
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		`<div class="box-number">5</div>`,
		"==[[Timing_Chart#Forge a Key|Forge a Key]]==\n# Check to see if you are able to forge a key.",
		"===[[Timing_Chart#Fight With a Creature|Fight With a Creature]]===",
		"Gain 1 {{Aember}} from the common supply.",
		"'''Note:''' Effects that use",
		"[[Category:Rules]]",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the page has no %q", want)
		}
	}

	if strings.Index(got, "This chart provides") > strings.Index(got, "__NOTOC__") {
		t.Error("the intro is not at the top")
	}

	i := strings.LastIndex(string(rb), "## DESTROYED")
	broken := string(rb[:i]) + "## DESTRUCTION" + string(rb)[i+len("## DESTROYED"):]
	if _, err := TimingChartWikitext(broken); err == nil {
		t.Error("a renamed part is not an error")
	}
}
