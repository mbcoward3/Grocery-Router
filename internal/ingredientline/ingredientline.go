// Package ingredientline reads an ingredient line as written ("1 (15 ounce) can black beans,
// drained") into a proposed quantity, name and preparation. It is deterministic and only
// proposes: a member reviews every imported line in the Recipe edit screen before it is saved
// (RECIPE_LIBRARY_SPEC §3.9), and anything it cannot read is left for them. Its cases follow the
// table of tricky lines in Tandoor's ingredient parser tests (behavior only; no code is copied).
package ingredientline

import (
	"regexp"
	"strings"
)

// Quantity is a proposed amount in the content format (ingest.Quantity): Kind is exact, range or
// unspecified; amounts are "2", "1/2" or "1 1/2"; Unit is a unit key; Package is set instead of
// Unit for "1 (15 ounce) can".
type Quantity struct {
	Kind    string
	Amount  string
	Maximum string
	Unit    string
	Package *Package
}

// Package is a counted container with an optional stated size.
type Package struct {
	Type string
	Size string
	Unit string
}

// Line is one parsed ingredient line.
type Line struct {
	Quantity    Quantity
	Name        string
	Preparation string
	// Note is what the line says in parentheses or after a slash, such as a second measurement
	// ("140 grams") or "warm".
	Note     string
	Optional bool
}

var unicodeFractions = map[rune]string{
	'½': "1/2", '⅓': "1/3", '⅔': "2/3", '¼': "1/4", '¾': "3/4", '⅕': "1/5", '⅖': "2/5", '⅗': "3/5",
	'⅘': "4/5", '⅙': "1/6", '⅚': "5/6", '⅛': "1/8", '⅜': "3/8", '⅝': "5/8", '⅞': "7/8",
}

// unitAliases maps written units to the server's unit keys (internal/ingest/units.go).
var unitAliases = map[string]string{
	"cup": "cup", "cups": "cup", "c": "cup",
	"tablespoon": "tbsp", "tablespoons": "tbsp", "tbsp": "tbsp", "tbsps": "tbsp", "tbs": "tbsp", "tbl": "tbsp",
	"teaspoon": "tsp", "teaspoons": "tsp", "tsp": "tsp", "tsps": "tsp",
	"ounce": "oz", "ounces": "oz", "oz": "oz",
	"pound": "lb", "pounds": "lb", "lb": "lb", "lbs": "lb",
	"gram": "g", "grams": "g", "g": "g", "gr": "g",
	"kilogram": "kg", "kilograms": "kg", "kg": "kg", "kgs": "kg",
	"milliliter": "ml", "milliliters": "ml", "millilitre": "ml", "millilitres": "ml", "ml": "ml",
	"liter": "l", "liters": "l", "litre": "l", "litres": "l", "l": "l",
	"pint": "pint", "pints": "pint", "pt": "pint",
	"quart": "quart", "quarts": "quart", "qt": "quart",
	"gallon": "gallon", "gallons": "gallon", "gal": "gallon",
	"clove": "clove", "cloves": "clove",
	"slice": "slice", "slices": "slice",
	"leaf": "leaf", "leaves": "leaf",
	"bunch": "bunch", "bunches": "bunch",
	"sprig": "sprig", "sprigs": "sprig",
}

// packageTypes are containers counted as packages ("2 cans", "1 (8 ounce) package").
var packageTypes = map[string]string{
	"can": "can", "cans": "can", "jar": "jar", "jars": "jar", "package": "package", "packages": "package",
	"pkg": "package", "bag": "bag", "bags": "bag", "box": "box", "boxes": "box", "bottle": "bottle",
	"bottles": "bottle", "carton": "carton", "cartons": "carton", "container": "container",
	"containers": "container", "stick": "stick", "sticks": "stick", "envelope": "envelope",
	"envelopes": "envelope", "packet": "packet", "packets": "packet", "block": "block", "blocks": "block",
}

const amountPattern = `(\d+\s+\d+/\d+|\d+/\d+|\d+(?:\.\d+)?)`

var (
	leadingAmount = regexp.MustCompile(`^` + amountPattern + `(?:\s*(?:-|–|—|to|or)\s*` + amountPattern + `)?\s*`)
	packageSize   = regexp.MustCompile(`^\(\s*` + amountPattern + `[\s-]*([a-zA-Z. ]+?)\s*\)\s*`)
	optionalMark  = regexp.MustCompile(`(?i)\s*(?:,\s*optional\b|\(\s*optional\s*\))`)
	spaces        = regexp.MustCompile(`\s+`)
	mixedFraction = regexp.MustCompile(`(\d)\s*([⁄/])\s*(\d)`)
	commaDecimal  = regexp.MustCompile(`^(\d+),(\d+)\b`)
	leadingMarks  = regexp.MustCompile(`^[\s,.\-–—|=+#*_•·]+`)
	// alternateMeasure is a second measurement after the unit: "/140 grams" or "(210 grams)".
	alternateMeasure = regexp.MustCompile(`^\s*(?:/\s*` + amountPattern + `\s*([a-zA-Z.]+(?:\s+oz)?)|\(\s*([^()]*)\))\s*`)
	parenthetical    = regexp.MustCompile(`\s*\(([^()]*)\)`)
)

// Parse reads one ingredient line. A line without a leading amount ("salt to taste") gets an
// unspecified quantity and keeps its whole text as the name.
func Parse(text string) Line {
	line := Line{Quantity: Quantity{Kind: "unspecified"}}
	text = normalize(text)
	if optionalMark.MatchString(text) {
		line.Optional = true
		text = strings.TrimSpace(optionalMark.ReplaceAllString(text, ""))
	}

	rest := text
	if match := leadingAmount.FindStringSubmatch(rest); match != nil {
		amount, maximum := cleanAmount(match[1]), cleanAmount(match[2])
		rest = rest[len(match[0]):]
		line.Quantity = Quantity{Kind: "exact", Amount: amount}
		if maximum != "" && maximum != amount {
			line.Quantity.Kind, line.Quantity.Maximum = "range", maximum
		}
		rest = readMeasure(rest, &line.Quantity)
		if line.Quantity.Package == nil {
			if match := alternateMeasure.FindStringSubmatch(rest); match != nil {
				rest = rest[len(match[0]):]
				line.addNote(strings.TrimSpace(strings.Join([]string{cleanAmount(match[1]), match[2], match[3]}, " ")))
			}
		}
	}

	rest = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rest), "of "))
	name, preparation, _ := strings.Cut(rest, ",")
	for _, match := range parenthetical.FindAllStringSubmatch(name, -1) {
		line.addNote(strings.TrimSpace(match[1]))
	}
	for _, match := range parenthetical.FindAllStringSubmatch(preparation, -1) {
		line.addNote(strings.TrimSpace(match[1]))
	}
	line.Name = strings.TrimSpace(parenthetical.ReplaceAllString(name, ""))
	line.Preparation = strings.Trim(strings.TrimSpace(parenthetical.ReplaceAllString(preparation, "")), ", ")
	return line
}

func (line *Line) addNote(note string) {
	note = strings.TrimSpace(note)
	switch {
	case note == "":
	case line.Note == "":
		line.Note = note
	default:
		line.Note += "; " + note
	}
}

// readMeasure reads what follows an amount: "(15 ounce) can", "can", "cups", or nothing (each).
func readMeasure(rest string, quantity *Quantity) string {
	if match := packageSize.FindStringSubmatch(rest); match != nil {
		after := rest[len(match[0]):]
		word, remainder := firstWord(after)
		if container, ok := packageTypes[word]; ok {
			quantity.Package = &Package{Type: container}
			if unit, ok := unitKey(match[2]); ok {
				quantity.Package.Size, quantity.Package.Unit = cleanAmount(match[1]), unit
			}
			return remainder
		}
	}
	word, remainder := firstWord(rest)
	if sizeWords[word] || word == "big" {
		if next, after := firstWord(remainder); unitAliases[next] != "" || packageTypes[next] != "" {
			word, remainder = next, after
		}
	}
	if two, remainderTwo := firstWord(remainder); (word == "fl" || word == "fluid") && (two == "oz" || two == "ounce" || two == "ounces") {
		quantity.Unit = "floz"
		return remainderTwo
	}
	if unit, ok := unitAliases[word]; ok {
		quantity.Unit = unit
		return remainder
	}
	if container, ok := packageTypes[word]; ok {
		quantity.Package = &Package{Type: container}
		return remainder
	}
	quantity.Unit = "each"
	return rest
}

// firstWord returns the first word, lowercased without a trailing period, and the text after it.
func firstWord(text string) (string, string) {
	text = strings.TrimSpace(text)
	end := strings.IndexAny(text, " ,/()")
	if end < 0 {
		end = len(text)
	}
	return strings.TrimSuffix(strings.ToLower(text[:end]), "."), text[end:]
}

func unitKey(written string) (string, bool) {
	words := strings.Fields(strings.ToLower(strings.ReplaceAll(written, ".", " ")))
	if len(words) == 2 && (words[0] == "fl" || words[0] == "fluid") {
		return "floz", true
	}
	if len(words) != 1 {
		return "", false
	}
	unit, ok := unitAliases[words[0]]
	return unit, ok
}

// normalize turns unicode fractions into "1/2" (with a space after a whole number) and
// collapses whitespace.
func normalize(text string) string {
	var builder strings.Builder
	for _, r := range text {
		if fraction, ok := unicodeFractions[r]; ok {
			builder.WriteString(" " + fraction + " ")
			continue
		}
		builder.WriteRune(r)
	}
	text = mixedFraction.ReplaceAllString(builder.String(), "$1/$3")
	text = strings.TrimSpace(spaces.ReplaceAllString(text, " "))
	text = commaDecimal.ReplaceAllString(text, "$1.$2")
	return strings.TrimRight(leadingMarks.ReplaceAllString(text, ""), ", ")
}

// cleanAmount drops a zero whole part ("0 1/2") and trailing zeros of decimals the content
// format stores as written.
func cleanAmount(amount string) string {
	amount = strings.TrimSpace(spaces.ReplaceAllString(amount, " "))
	amount = strings.TrimPrefix(amount, "0 ")
	return amount
}

// sizeWords describe an item without changing what is bought.
var sizeWords = map[string]bool{"large": true, "medium": true, "small": true, "extra-large": true, "jumbo": true, "whole": true, "fresh": true}

// ItemName is the line's name without leading size words, for finding the grocery item
// ("large eggs" finds "Eggs").
func ItemName(name string) string {
	words := strings.Fields(name)
	for len(words) > 1 && sizeWords[strings.ToLower(words[0])] {
		words = words[1:]
	}
	return strings.Join(words, " ")
}
