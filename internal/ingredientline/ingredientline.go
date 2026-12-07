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
	// servingPhrase ends an item name: "pepper to taste", "parsley for garnish".
	servingPhrase = regexp.MustCompile(`(?i)\s+(?:to taste|for (?:serving|garnish|frying|greasing|topping)|as needed)\b.*$`)
	parenthetical = regexp.MustCompile(`\s*\(([^()]*)\)`)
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
	for allDescriptors(name) && preparation != "" {
		next, after, _ := strings.Cut(preparation, ",")
		name, preparation = name+" "+strings.TrimSpace(next), after
	}

	for _, match := range parenthetical.FindAllStringSubmatch(name, -1) {
		line.addNote(strings.TrimSpace(match[1]))
	}
	for _, match := range parenthetical.FindAllStringSubmatch(preparation, -1) {
		line.addNote(strings.TrimSpace(match[1]))
	}
	name = strings.TrimSpace(parenthetical.ReplaceAllString(name, ""))
	if match := servingPhrase.FindStringIndex(name); match != nil && match[0] > 0 {
		phrase := strings.TrimSpace(name[match[0]:])
		name = strings.TrimSpace(name[:match[0]])
		if preparation == "" {
			preparation = phrase
		} else {
			preparation = phrase + ", " + preparation
		}
	}
	if line.Quantity.Unit == "each" {
		words := strings.Fields(name)
		if last := len(words) - 1; last > 0 {
			if unit := trailingUnits[strings.ToLower(words[last])]; unit != "" {
				line.Quantity.Unit, name = unit, strings.Join(words[:last], " ")
			}
		}
	}
	line.Name = name
	line.Preparation = strings.Trim(strings.TrimSpace(parenthetical.ReplaceAllString(preparation, "")), ", ")
	return line
}

// trailingUnits are units written after the item: "3 garlic cloves", "4 thyme sprigs".
var trailingUnits = map[string]string{"clove": "clove", "cloves": "clove", "sprig": "sprig", "sprigs": "sprig"}

func allDescriptors(text string) bool {
	words := strings.Fields(text)
	for _, word := range words {
		if !isDescriptor(word) && !protected[strings.ToLower(word)] {
			return false
		}
	}
	return len(words) > 0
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
	if isDescriptor(word) {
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

// descriptors describe an ingredient without changing which grocery item is bought: its size or
// how it is cut ("2 large eggs", "finely chopped onion"). Shredded, sliced, diced and grated are
// not among them: they are forms bought as such. Descriptors are dropped from the front and end
// of an item name.
var descriptors = map[string]bool{
	"large": true, "medium": true, "med": true, "small": true, "extra-large": true, "jumbo": true,
	"big": true, "freshly": true, "plain": true, "ripe": true, "chopped": true, "minced": true,
	"cubed": true, "packed": true,
	"softened": true, "melted": true, "cold": true, "warm": true, "room-temperature": true,
	"finely": true, "thinly": true, "coarsely": true, "roughly": true, "lightly": true,
	"organic": true, "good-quality": true, "store-bought": true, "homemade": true, "about": true,
	"approximately": true, "or": true,
}

// protected words change what is bought and are never dropped (CATALOG_INGEST_SPEC §5.7):
// "unsalted butter" is not Butter. They still count as describing words when a line puts them
// before a comma ("boneless, skinless chicken thighs").
var protected = map[string]bool{
	"fresh": true, "dried": true, "frozen": true, "canned": true, "whole": true, "ground": true,
	"sweetened": true, "unsweetened": true, "salted": true, "unsalted": true, "raw": true,
	"cooked": true, "boneless": true, "bone-in": true, "skin-on": true, "skinless": true,
	"low-sodium": true, "kosher": true,
}

// ItemName is the line's name without its leading and trailing descriptors, for finding or naming
// the grocery item ("large eggs" finds "Eggs"; "petite diced tomatoes" keeps "diced"). A name of
// descriptors only is kept as written.
func ItemName(name string) string {
	words := strings.Fields(name)
	for len(words) > 1 && isDescriptor(words[0]) {
		words = words[1:]
	}
	for len(words) > 1 && (isDescriptor(words[len(words)-1]) || forms[singular(strings.ToLower(words[len(words)-1]))] != "") {
		words = words[:len(words)-1]
	}
	return strings.Join(words, " ")
}

// forms are cuts sold as such ("shredded cheese", "sliced pepperoncini"). Before the item they
// are part of it; after it ("onion, sliced") they are preparation. A line measured in slices
// asks for the sliced form.
var forms = map[string]string{
	"sliced": "sliced", "slice": "sliced", "shredded": "shredded", "diced": "diced", "grated": "grated",
}

func isDescriptor(word string) bool {
	return descriptors[strings.Trim(strings.ToLower(word), ",")]
}

// Item is a household grocery item a line can name.
type Item struct {
	ID   int64
	Name string
}

// Mapping is a line the household already mapped: its text as written and the item chosen.
type Mapping struct {
	SourceText string
	ItemID     int64
}

// Matcher proposes the grocery item for a line. It first uses what the household already
// decided: a line whose item name reads the same as one already mapped gets that line's item
// (most often chosen; a tie decides nothing). Otherwise every word of an item's name must be in
// the line's and both must end in the same noun, so "Roma tomatoes" finds Tomato while "garlic
// powder" never finds Garlic; the item naming most of the line wins.
type Matcher struct {
	items   []Item
	byID    map[int64]Item
	learned map[string]int64
}

// NewMatcher learns from the household's mapped lines.
func NewMatcher(items []Item, mappings []Mapping) *Matcher {
	matcher := &Matcher{items: items, byID: make(map[int64]Item, len(items)), learned: map[string]int64{}}
	for _, item := range items {
		matcher.byID[item.ID] = item
	}
	votes := map[string]map[int64]int{}
	for _, mapping := range mappings {
		if _, ok := matcher.byID[mapping.ItemID]; !ok {
			continue
		}
		key := LineKey(mapping.SourceText)
		if key == "" {
			continue
		}
		if votes[key] == nil {
			votes[key] = map[int64]int{}
		}
		votes[key][mapping.ItemID]++
	}
	for key, counts := range votes {
		best, bestCount, tied := int64(0), 0, false
		for id, count := range counts {
			switch {
			case count > bestCount:
				best, bestCount, tied = id, count, false
			case count == bestCount:
				tied = true
			}
		}
		if !tied {
			matcher.learned[key] = best
		}
	}
	return matcher
}

// LineKey is how a line's item reads once amounts, units, preparation, notes, descriptors, case
// and plurals are set aside: "2-3 tbsp Mayo" and "mayo, to taste" are both "mayo".
func LineKey(sourceText string) string {
	return strings.Join(nameWords(ItemName(Parse(sourceText).Name)), " ")
}

// Match proposes the item for one line, by its text as written.
func (matcher *Matcher) Match(sourceText string) (Item, bool) {
	key := LineKey(sourceText)
	if key == "" {
		return Item{}, false
	}
	if id, ok := matcher.learned[key]; ok {
		return matcher.byID[id], true
	}
	parsed := Parse(sourceText)
	line := strings.Fields(key)
	noun := head(line)
	// The form a line asks for may sit in its unit or preparation: "8 slices cheddar",
	// "cheddar, shredded".
	if parsed.Quantity.Unit == "slice" {
		line = append(line, "sliced")
	}
	for _, word := range nameWords(parsed.Preparation) {
		if form := forms[word]; form != "" {
			line = append(line, form)
		}
	}
	best, bestWords := Item{}, 0
	for _, item := range matcher.items {
		words := nameWords(ItemName(item.Name))
		if len(words) == 0 || len(words) <= bestWords || head(words) != noun {
			continue
		}
		if containsAll(line, words) {
			best, bestWords = item, len(words)
		}
	}
	return best, bestWords > 0
}

// head is a name's noun: its last word that is not a form ("Cheddar Cheese Slices" is cheese).
func head(words []string) string {
	for index := len(words) - 1; index >= 0; index-- {
		if forms[words[index]] == "" {
			return words[index]
		}
	}
	return ""
}

func nameWords(name string) []string {
	fields := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool {
		return r == ' ' || r == '-' || r == ',' || r == '(' || r == ')' || r == '/'
	})
	for index, word := range fields {
		fields[index] = singular(word)
		if form := forms[fields[index]]; form != "" {
			fields[index] = form
		}
	}
	return fields
}

// singular is a plain English singular, enough to compare names: eggs, tomatoes, berries, leaves.
func singular(word string) string {
	switch {
	case len(word) > 4 && strings.HasSuffix(word, "ies"):
		return word[:len(word)-3] + "y"
	case len(word) > 4 && strings.HasSuffix(word, "ves"):
		return word[:len(word)-3] + "f"
	case len(word) > 3 && (strings.HasSuffix(word, "oes") || strings.HasSuffix(word, "shes") || strings.HasSuffix(word, "ches")):
		return word[:len(word)-2]
	case len(word) > 3 && strings.HasSuffix(word, "s") && !strings.HasSuffix(word, "ss"):
		return word[:len(word)-1]
	}
	return word
}

func containsAll(words, wanted []string) bool {
	have := make(map[string]bool, len(words))
	for _, word := range words {
		have[word] = true
	}
	for _, word := range wanted {
		if !have[word] {
			return false
		}
	}
	return true
}
