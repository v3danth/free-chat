// Package cities is the list of cities a person may say they are in: every
// city of more than 15,000 people, by country. Drift guesses a city from
// the network address, and the guess is often the wrong town or none at
// all, so a person may pick their own, but only from their own country.
//
// The list is GeoNames' cities15000 (geonames.org, CC BY 4.0, see NOTICE),
// cut down to country, name and the name without accents.
package cities

import (
	_ "embed"
	"strings"
	"sync"
)

//go:embed cities.tsv
var table string

// city is one row: the name people see, and what a search is matched
// against (the name, and the name without accents, in lower case).
type city struct {
	name  string
	folds [2]string
}

// byCountry is the table, read once on first use: a server that never
// offers the choice never pays for it. Within a country the biggest city
// is first, so a short search shows the likely answers.
var byCountry = sync.OnceValue(func() map[string][]city {
	list := make(map[string][]city, 250)
	for line := range strings.Lines(table) {
		country, rest, ok := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
		if !ok {
			continue
		}
		name, plain, _ := strings.Cut(rest, "\t")
		c := city{name: name, folds: [2]string{strings.ToLower(name), strings.ToLower(plain)}}
		list[country] = append(list[country], c)
	}
	return list
})

// Has reports whether country (an ISO code, "IN") has a city of exactly
// this name. It is the check on a saved choice, so it takes only a name
// Search hands out.
func Has(country, name string) bool {
	for _, c := range byCountry()[country] {
		if c.name == name {
			return true
		}
	}
	return false
}

// Search is up to limit cities of country whose name starts with query,
// case and accents aside, the biggest first. An empty query is the
// country's biggest cities.
func Search(country, query string, limit int) []string {
	query = strings.ToLower(strings.TrimSpace(query))
	found := make([]string, 0, limit)
	for _, c := range byCountry()[country] {
		if len(found) == limit {
			break
		}
		if strings.HasPrefix(c.folds[0], query) || (c.folds[1] != "" && strings.HasPrefix(c.folds[1], query)) {
			found = append(found, c.name)
		}
	}
	return found
}
