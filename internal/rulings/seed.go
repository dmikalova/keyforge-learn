package rulings

import _ "embed"

// TimingChartSeed is the first text of the Comprehensive Timing Chart, from
// sources/rulings/eoa-comprehensive-timing-chart.md of keyforge-data. A manual
// rulings-import -seed writes it once, into an empty document; the review
// edits it after.
//
//go:embed seed/comprehensive-timing-chart.md
var TimingChartSeed string
