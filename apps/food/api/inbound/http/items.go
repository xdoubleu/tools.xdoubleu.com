package http

import (
	"math"
	"strconv"
	"strings"

	"tools.xdoubleu.com/apps/food/api/inbound/amount"
)

// Item is something to buy, or a line of a meal without a recipe.
type Item struct {
	Name string `json:"name" maxLength:"200" pattern:"\\S"`
	// 0 when it doesn't matter how much.
	Amount float64 `json:"amount" minimum:"0" maximum:"999999"`
	Unit   string  `json:"unit"                                maxLength:"50"`
}

// A meal keeps its items as text: a line for each, with tabs between its name,
// amount and unit.
const (
	itemEnd   = "\n"
	itemSplit = "\t"
	itemParts = 3
)

func readItems(text string) []Item {
	items := []Item{}
	for line := range strings.SplitSeq(text, itemEnd) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := append(strings.SplitN(line, itemSplit, itemParts), "", "")
		// The shopping list can't read anything else either.
		number, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
		if err != nil {
			number = 0
		}
		items = append(items, Item{Name: parts[0], Amount: number, Unit: parts[2]})
	}
	return items
}

func writeItems(items []Item) string {
	return strings.Join(listOf(items, func(i Item) string {
		parts := []string{oneLine(i.Name)}
		if i.Amount > 0 {
			parts = append(parts, amount.Format(i.Amount))
			if unit := oneLine(i.Unit); unit != "" {
				parts = append(parts, unit)
			}
		}
		return strings.Join(parts, itemSplit)
	}), itemEnd)
}

// oneLine takes out the line ends and tabs, which would split an item in two.
func oneLine(text string) string { return strings.Join(strings.Fields(text), " ") }

// rounded drops what is left over from adding up fractions.
func rounded(number float64) float64 {
	const thousandths = 1000
	return math.Round(number*thousandths) / thousandths
}
