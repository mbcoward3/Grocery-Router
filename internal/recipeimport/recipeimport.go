// Package recipeimport reads one recipe page into an unsaved draft for the Recipe edit screen
// (RECIPE_LIBRARY_SPEC §3.9). It fetches a single member-named page with the catalog's safe
// fetcher, reads the page's Schema.org Recipe data, and stores nothing. Ingredient lines carry
// only their text; the member picks each line's grocery item and amount before saving.
package recipeimport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/mbcoward3/grocery-router/internal/catalog/extract"
	"github.com/mbcoward3/grocery-router/internal/catalog/safefetch"
)

// DefaultStepSection names steps that a page lists outside any HowToSection.
const DefaultStepSection = "Method"

// Draft is an imported recipe before the member reviews it.
type Draft struct {
	Name                string
	ImageURL            string
	Yield               string
	HandsOnMinutes      *int64
	UnattendedMinutes   *int64
	IngredientLines     []string
	InstructionSections []Section
	Attribution         string
	URL                 string
}

// Section is a named group of steps.
type Section struct {
	Name  string
	Steps []string
}

// Kind classifies why an import failed.
type Kind string

// Failure kinds, as the API reports them.
const (
	KindInvalidURL Kind = "invalid_url"
	KindRefused    Kind = "fetch_refused"
	KindFailed     Kind = "fetch_failed"
	KindNoRecipe   Kind = "no_recipe"
)

// Error is an import failure with a message a member can act on.
type Error struct {
	Kind    Kind
	Message string
	Err     error
}

func (err *Error) Error() string {
	if err.Err != nil {
		return fmt.Sprintf("%s: %s: %v", err.Kind, err.Message, err.Err)
	}
	return string(err.Kind) + ": " + err.Message
}

func (err *Error) Unwrap() error { return err.Err }

// Fetcher performs one safe fetch; *safefetch.Client satisfies it.
type Fetcher interface {
	Fetch(ctx context.Context, request safefetch.Request) (safefetch.Response, error)
}

// Importer imports recipe pages.
type Importer struct {
	fetcher Fetcher
}

// New returns an Importer that fetches with fetcher.
func New(fetcher Fetcher) *Importer {
	return &Importer{fetcher: fetcher}
}

// Import fetches rawURL and returns its first Schema.org recipe as a draft. Failures are *Error.
func (importer *Importer) Import(ctx context.Context, rawURL string) (Draft, error) {
	target, err := linkURL(rawURL)
	if err != nil {
		return Draft{}, &Error{Kind: KindInvalidURL, Message: "Enter the full https:// link to a recipe page.", Err: err}
	}
	hosts := siteHosts(target.Hostname())
	response, err := importer.fetcher.Fetch(ctx, safefetch.Request{
		URL: target.String(), Profile: safefetch.PageProfile, AllowedHosts: hosts,
	})
	if err != nil {
		return Draft{}, fetchError(err)
	}
	if response.Status < 200 || response.Status > 299 {
		return Draft{}, statusError(response.Status)
	}
	result, err := extract.Extract(response.Body, response.FinalURL, hosts)
	if err != nil {
		return Draft{}, &Error{Kind: KindFailed, Message: "The page could not be read.", Err: err}
	}
	url := result.CanonicalURL
	if url == "" {
		url = response.FinalURL
	}
	return draftFrom(result, url)
}

// MaxPageBlocks bounds how many JSON-LD blocks a browser handoff may send.
const MaxPageBlocks = 50

// FromPage reads recipe data a member's browser sent from the page they have open (the
// "Send to Grocery Router" bookmarklet or Shortcut, RECIPE_LIBRARY_SPEC §3.9). Nothing is
// fetched: blocks are the page's JSON-LD scripts, read with the same extraction as an import
// by link, and pageURL is where the page says it lives. Failures are *Error.
func FromPage(pageURL string, blocks []string) (Draft, error) {
	target, err := linkURL(pageURL)
	if err != nil {
		return Draft{}, &Error{Kind: KindInvalidURL, Message: "The page's address is not an https:// link.", Err: err}
	}
	if len(blocks) == 0 || len(blocks) > MaxPageBlocks {
		return Draft{}, &Error{Kind: KindNoRecipe, Message: "No recipe was found on this page. The site may not publish recipe data; enter it by hand instead."}
	}
	var page strings.Builder
	page.WriteString("<!doctype html><html><head>")
	for _, block := range blocks {
		// A block came from inside a script element, so it cannot contain a closing tag; one that
		// does was not sent by a browser and is refused.
		if strings.Contains(strings.ToLower(block), "</script") {
			return Draft{}, &Error{Kind: KindNoRecipe, Message: "The recipe data sent from this page could not be read."}
		}
		page.WriteString(`<script type="application/ld+json">`)
		page.WriteString(block)
		page.WriteString("</script>")
	}
	page.WriteString("</head><body></body></html>")
	result, err := extract.Extract([]byte(page.String()), target.String(), siteHosts(target.Hostname()))
	if err != nil {
		return Draft{}, &Error{Kind: KindNoRecipe, Message: "The recipe data sent from this page could not be read.", Err: err}
	}
	return draftFrom(result, target.String())
}

// draftFrom reads the first recipe node of an extraction as a draft from pageURL.
func draftFrom(result extract.Result, pageURL string) (Draft, error) {
	if len(result.Nodes) == 0 {
		return Draft{}, &Error{Kind: KindNoRecipe, Message: "No recipe was found on this page. The site may not publish recipe data; enter it by hand instead."}
	}
	draft, err := FromNode(result.Nodes[0].Raw)
	if err != nil {
		return Draft{}, &Error{Kind: KindNoRecipe, Message: "The recipe on this page could not be read.", Err: err}
	}
	draft.URL = pageURL
	if draft.Attribution == "" {
		if parsed, err := url.Parse(pageURL); err == nil {
			draft.Attribution = strings.TrimPrefix(parsed.Hostname(), "www.")
		}
	}
	return draft, nil
}

// pageURL trims a pasted link and drops its fragment, which never reaches the server.
func linkURL(raw string) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, err
	}
	parsed.Fragment, parsed.RawFragment = "", ""
	return safefetch.ValidateURL(parsed.String())
}

// siteHosts allows the link's host and its www or bare twin, the redirect most sites make.
func siteHosts(host string) []string {
	host = safefetch.NormalizeHost(host)
	if bare, ok := strings.CutPrefix(host, "www."); ok {
		return []string{host, bare}
	}
	return []string{host, "www." + host}
}

func fetchError(err error) error {
	switch safefetch.KindOf(err) {
	case safefetch.KindPolicy:
		return &Error{Kind: KindRefused, Message: "That link can't be fetched: it redirects to another site or is not a public web address. Open it in a browser and paste the final page's link.", Err: err}
	case safefetch.KindTooLarge, safefetch.KindMediaType:
		return &Error{Kind: KindFailed, Message: "The link is not a web page that can be read.", Err: err}
	case safefetch.KindTimeout:
		return &Error{Kind: KindFailed, Message: "The site took too long to answer. Try again, or enter the recipe by hand.", Err: err}
	default:
		return &Error{Kind: KindFailed, Message: "The site could not be reached. Try again, or enter the recipe by hand.", Err: err}
	}
}

func statusError(status int) error {
	switch status {
	case 401, 403, 429, 451:
		return &Error{Kind: KindRefused, Message: fmt.Sprintf("The site refused the request (HTTP %d). Open the recipe in your browser and use Send to Grocery Router, or enter it by hand.", status)}
	case 404, 410:
		return &Error{Kind: KindFailed, Message: fmt.Sprintf("The page was not found (HTTP %d). Check the link.", status)}
	default:
		return &Error{Kind: KindFailed, Message: fmt.Sprintf("The site answered with an error (HTTP %d). Try again, or enter the recipe by hand.", status)}
	}
}

// node is the part of a Schema.org Recipe a draft uses. Fields vary in shape between sites, so
// each is decoded leniently.
type node struct {
	Name         json.RawMessage `json:"name"`
	Image        json.RawMessage `json:"image"`
	Yield        json.RawMessage `json:"recipeYield"`
	PrepTime     json.RawMessage `json:"prepTime"`
	CookTime     json.RawMessage `json:"cookTime"`
	Ingredients  json.RawMessage `json:"recipeIngredient"`
	Instructions json.RawMessage `json:"recipeInstructions"`
	Publisher    json.RawMessage `json:"publisher"`
}

// FromNode reads a Schema.org Recipe node into a draft. URL is left for the caller.
func FromNode(raw json.RawMessage) (Draft, error) {
	var recipe node
	if err := json.Unmarshal(raw, &recipe); err != nil {
		return Draft{}, err
	}
	draft := Draft{
		Name:              firstText(recipe.Name),
		ImageURL:          imageURL(recipe.Image),
		Yield:             yieldText(recipe.Yield),
		HandsOnMinutes:    minutes(recipe.PrepTime),
		UnattendedMinutes: minutes(recipe.CookTime),
		Attribution:       firstText(field(recipe.Publisher, "name")),
	}
	for _, line := range texts(recipe.Ingredients) {
		if line = cleanText(line); line != "" {
			draft.IngredientLines = append(draft.IngredientLines, line)
		}
	}
	draft.InstructionSections = instructions(recipe.Instructions)
	if draft.Name == "" && len(draft.IngredientLines) == 0 && len(draft.InstructionSections) == 0 {
		return Draft{}, errors.New("recipe node has no name, ingredients, or instructions")
	}
	return draft, nil
}

// instructions reads recipeInstructions: a string, a list of strings or HowToSteps, or
// HowToSections. Steps outside any section go in one DefaultStepSection, in page order.
func instructions(raw json.RawMessage) []Section {
	var sections []Section
	loose := -1
	addLoose := func(step string) {
		if step = cleanText(step); step == "" {
			return
		}
		if loose < 0 {
			sections = append(sections, Section{Name: DefaultStepSection})
			loose = len(sections) - 1
		}
		sections[loose].Steps = append(sections[loose].Steps, step)
	}
	var single string
	if json.Unmarshal(raw, &single) == nil {
		for _, step := range splitLines(single) {
			addLoose(step)
		}
		return sections
	}
	for _, item := range list(raw) {
		var text string
		if json.Unmarshal(item, &text) == nil {
			addLoose(text)
			continue
		}
		if isType(item, "HowToSection") {
			section := Section{Name: cleanText(firstText(field(item, "name")))}
			if section.Name == "" {
				section.Name = DefaultStepSection
			}
			for _, step := range list(field(item, "itemListElement")) {
				section.Steps = append(section.Steps, stepTexts(step)...)
			}
			if len(section.Steps) > 0 {
				sections = append(sections, section)
			}
			continue
		}
		for _, step := range stepTexts(item) {
			addLoose(step)
		}
	}
	return sections
}

// stepTexts reads one HowToStep (or HowToDirection, or plain string) as cleaned step text.
func stepTexts(raw json.RawMessage) []string {
	var text string
	if json.Unmarshal(raw, &text) != nil {
		text = firstText(field(raw, "text"))
		if text == "" {
			text = firstText(field(raw, "name"))
		}
		if text == "" {
			var steps []string
			for _, nested := range list(field(raw, "itemListElement")) {
				steps = append(steps, stepTexts(nested)...)
			}
			return steps
		}
	}
	if text = cleanText(text); text == "" {
		return nil
	}
	return []string{text}
}

func isType(raw json.RawMessage, want string) bool {
	for _, value := range texts(field(raw, "@type")) {
		if value == want {
			return true
		}
	}
	return false
}

// field returns one property of a JSON object, or nil.
func field(raw json.RawMessage, name string) json.RawMessage {
	var object map[string]json.RawMessage
	if json.Unmarshal(raw, &object) != nil {
		// A list of objects (publisher: [{...}]) uses its first entry.
		if items := list(raw); len(items) > 0 && string(items[0]) != string(raw) {
			return field(items[0], name)
		}
		return nil
	}
	return object[name]
}

// list returns a JSON array's elements, or the value itself as a one-element list.
func list(raw json.RawMessage) []json.RawMessage {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) == nil {
		return items
	}
	return []json.RawMessage{raw}
}

// texts returns the strings and numbers in a value or list, as text.
func texts(raw json.RawMessage) []string {
	var values []string
	for _, item := range list(raw) {
		var text string
		if json.Unmarshal(item, &text) == nil {
			values = append(values, text)
			continue
		}
		var number json.Number
		if json.Unmarshal(item, &number) == nil {
			values = append(values, number.String())
		}
	}
	return values
}

func firstText(raw json.RawMessage) string {
	for _, value := range texts(raw) {
		if value = cleanText(value); value != "" {
			return value
		}
	}
	return ""
}

// imageURL reads image as a URL, an ImageObject, or a list of either, and keeps the first
// absolute http(s) URL.
func imageURL(raw json.RawMessage) string {
	for _, item := range list(raw) {
		candidate := firstText(item)
		if candidate == "" {
			candidate = firstText(field(item, "url"))
		}
		if parsed, err := url.ParseRequestURI(candidate); err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host != "" {
			return candidate
		}
	}
	return ""
}

// yieldText prefers a yield with words ("4 servings") over a bare number ("4").
func yieldText(raw json.RawMessage) string {
	values := texts(raw)
	for _, value := range values {
		if value = cleanText(value); strings.ContainsFunc(value, isLetter) {
			return value
		}
	}
	return firstText(raw)
}

func isLetter(r rune) bool { return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') }

var isoDuration = regexp.MustCompile(`^P(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+(?:\.\d+)?)S)?)?$`)

// minutes reads an ISO 8601 duration ("PT1H30M") as whole minutes, rounding seconds up. It
// returns nil when the value is absent or not a duration.
func minutes(raw json.RawMessage) *int64 {
	text := strings.ToUpper(firstText(raw))
	match := isoDuration.FindStringSubmatch(text)
	if match == nil || text == "P" || text == "PT" {
		return nil
	}
	number := func(index int) int64 {
		value, _ := strconv.ParseInt(match[index], 10, 64)
		return value
	}
	total := number(1)*24*60 + number(2)*60 + number(3)
	if match[4] != "" {
		seconds, _ := strconv.ParseFloat(match[4], 64)
		total += int64((seconds + 59) / 60)
	}
	return &total
}

var (
	tags          = regexp.MustCompile(`<[^>]*>`)
	whitespace    = regexp.MustCompile(`\s+`)
	spacedClosers = regexp.MustCompile(`\s+([.,;:!?)])`)
	lineBreaks    = regexp.MustCompile(`(?i)<br\s*/?>|</p>|</li>`)
)

// cleanText strips markup, decodes entities (twice, for sites that double-encode), and collapses
// whitespace.
func cleanText(value string) string {
	value = html.UnescapeString(value)
	value = tags.ReplaceAllString(value, " ")
	value = html.UnescapeString(value)
	value = whitespace.ReplaceAllString(value, " ")
	return strings.TrimSpace(spacedClosers.ReplaceAllString(value, "$1"))
}

func splitLines(value string) []string {
	value = html.UnescapeString(value)
	value = lineBreaks.ReplaceAllString(value, "\n")
	return strings.Split(value, "\n")
}
