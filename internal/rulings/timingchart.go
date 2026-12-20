package rulings

import (
	"fmt"
	"regexp"
	"strings"
)

// TimingChartPage is the Archon Arcana page of the abridged timing chart of the
// rulebook appendix. The rulebook is its source: learn builds the page, and
// nobody edits it on learn.
var TimingChartPage = AAPage{Key: "timing-chart", Title: TimingChart, Name: TimingChart}

// The parts of the Archon Arcana layout of the timing chart, in the style of
// Template:Timing_Chart/styles.css.
const (
	tcDownArrow  = "[[File:OOjs_UI_indicator_arrow-down.svg|class=down-arrow|frameless|link=|70px|alt=Down arrow]]"
	tcRightArrow = "[[File:OOjs_UI_icon_downTriangle-progressive.svg|class=right-arrow|frameless|link=|20px|alt=Arrow pointing right]]"
)

// tcSteps are the rulebook headings of the turn steps and their titles on
// Archon Arcana, in order. tcActions are the parts of step 3, and tcOther
// are the charts after the turn.
var (
	tcSteps = [][2]string{
		{"STEP 1: FORGE A KEY", "Forge a Key"},
		{"STEP 2: CHOOSE A HOUSE", "Choose a House"},
		{"STEP 3: PLAY, DISCARD, OR USE CARDS", "Play, Discard, or Use cards"},
		{"STEP 4: READY CARDS", "Ready Cards"},
		{"STEP 5: DRAW CARDS", "Draw Cards"},
	}
	tcActions = [][2]string{
		{"PLAY A CARD", "Play a Card"},
		{"FIGHT WITH A CREATURE", "Fight With a Creature"},
		{"REAP WITH A CREATURE", "Reap With a Creature"},
		{"USE AN ACTION OR OMNI ABILITY", "Use an Action or Omni Ability"},
	}
	tcOther = [][2]string{
		{"DAMAGE CHART", "Damage Chart"},
		{"DESTROYED", "Destroyed"},
	}
)

// tcSection is one ## part of the rulebook appendix: the text before its
// numbered list, and the list.
type tcSection struct {
	lead, steps []string
}

// timingChartAppendix is the heading of the appendix in rulebook.md.
const timingChartAppendix = "# APPENDIX: TIMING CHART"

// TimingChartWikitext builds the Archon Arcana page of the timing chart
// from the appendix of the rulebook Markdown. A heading that the layout
// does not know is an error, so a new rulebook does not lose a part.
func TimingChartWikitext(rulebook string) (string, error) {
	start, secs, intro, err := tcParse(rulebook)
	if err != nil {
		return "", err
	}

	known := map[string]bool{}
	for _, list := range [][][2]string{tcSteps, tcActions, tcOther} {
		for _, h := range list {
			if _, ok := secs[h[0]]; !ok {
				return "", fmt.Errorf("the rulebook timing chart has no %q", h[0])
			}

			known[h[0]] = true
		}
	}

	for h := range secs {
		if !known[h] {
			return "", fmt.Errorf("the timing chart layout has no place for %q", h)
		}
	}

	var b strings.Builder

	b.WriteString("{{Sharing}}\n<templatestyles src=\"Template:Timing_Chart/styles.css\" />\n")
	b.WriteString("<!-- This page is built from the rulebook by codex.keyforge.cards. " +
		"An edit here is overwritten by the next export. -->\n")

	for _, p := range intro {
		b.WriteString(tcInline(p, false) + "\n\n")
	}

	b.WriteString("__NOTOC__\n")

	for _, s := range start {
		b.WriteString(
			`<div class="timing-box" style="padding-left:10px"><div class="green-text">» ` +
				tcInline(s, false) + "</div></div>\n\n",
		)
	}

	for i, h := range tcSteps {
		fmt.Fprintf(
			&b,
			"<div class=\"timing-box\"><div class=\"box-number\">%d</div><div class=\"timing-text\">\n\n",
			i+1,
		)
		b.WriteString(tcPart(h, secs[h[0]], "=="))

		if i == 2 {
			for _, a := range tcActions {
				b.WriteString("<div class=\"small-timing-box\">" + tcRightArrow + "\n\n")
				b.WriteString(tcPart(a, secs[a[0]], "==="))
				b.WriteString("</div>\n\n")
			}
		}

		if i < len(tcSteps)-1 {
			b.WriteString(tcDownArrow + "\n")
		}

		b.WriteString("</div></div>\n\n")
	}

	b.WriteString(`<div class="timing-box" style="padding-left:10px"><div class="green-text">» ` +
		"“End of turn” effects resolve.</div></div>\n\n")
	b.WriteString("<div class=\"other-header\">\n\n==Other==\n</div>\n\n")

	for _, o := range tcOther {
		b.WriteString("<div class=\"other-timing-box\">\n\n")
		b.WriteString(tcPart(o, secs[o[0]], "==="))
		b.WriteString("</div>\n\n")
	}

	b.WriteString("{{RulesVersion}}\n{{RulesQuery}}\n[[Category:Rules]]\n{{SEO}}\n")

	return b.String(), nil
}

// tcPart writes the heading of one part, its lead text and its steps.
func tcPart(h [2]string, s tcSection, eq string) string {
	var b strings.Builder

	b.WriteString(eq + "[[Timing_Chart#" + h[1] + "|" + h[1] + "]]" + eq + "\n")

	for _, l := range s.lead {
		b.WriteString(tcInline(l, false) + "\n")
	}

	for _, st := range s.steps {
		b.WriteString("# " + tcInline(st, true) + "\n")
	}

	return b.String()
}

// tcListItem matches a numbered list item of the Markdown.
var tcListItem = regexp.MustCompile(`^[0-9]+\.\s+(.*)$`)

// tcParse splits the appendix into the lines before its first ## heading,
// its sections, and the text after the lists, which is the page intro.
func tcParse(
	rulebook string,
) (start []string, secs map[string]tcSection, intro []string, err error) {
	_, rest, ok := strings.Cut(rulebook, "\n"+timingChartAppendix+"\n")
	if !ok {
		return nil, nil, nil, fmt.Errorf("the rulebook has no %q", timingChartAppendix)
	}

	secs = map[string]tcSection{}

	var (
		cur  string
		sec  tcSection
		have bool
	)

	flush := func() {
		if have {
			secs[cur] = sec
		}
	}

	for line := range strings.SplitSeq(rest, "\n") {
		line = strings.TrimSpace(line)

		if strings.HasPrefix(line, "# ") {
			break
		}

		if h, ok := strings.CutPrefix(line, "## "); ok {
			flush()

			cur, sec, have = strings.TrimSpace(h), tcSection{}, true

			continue
		}

		switch {
		case line == "":
		case !have:
			start = append(start, strings.TrimSpace(strings.TrimPrefix(line, "- ")))
		case tcListItem.MatchString(line):
			sec.steps = append(sec.steps, tcListItem.FindStringSubmatch(line)[1])
		case len(sec.steps) > 0:
			// The rulebook prints the intro of the chart after the turn
			// steps, so text after a list belongs to the page.
			intro = append(intro, line)
		default:
			sec.lead = append(sec.lead, line)
		}
	}

	flush()

	return start, secs, intro, nil
}

// tcQuoted matches a quoted effect name, such as "After Reap".
var tcQuoted = regexp.MustCompile(`"([^"]+)"`)

// tcLinks are the rule terms of the chart that link to their pages.
var tcLinks = strings.NewReplacer(
	"active house", "[[active house]]",
	"archives", "[[archives]]",
	"Bonus Icon", "[[bonus icons|Bonus Icon]]",
	"chains", "[[Chains|chains]]",
	"warded", "[[Ward|warded]]",
	"armor", "[[armor]]",
	"Gain 1 from", "Gain 1 {{Aember}} from",
)

// tcInline writes one line of the chart: escaped, with curly quotes and the
// rule terms linked. In a step, each quoted effect name is bold.
func tcInline(s string, step bool) string {
	s = escapeWiki(s)

	if rest, ok := strings.CutPrefix(s, "Note: "); ok {
		s = "'''Note:''' " + rest
	}

	if step {
		s = tcQuoted.ReplaceAllString(s, "“'''$1'''”")
	} else {
		s = tcQuoted.ReplaceAllString(s, "“$1”")
	}

	return tcLinks.Replace(s)
}
