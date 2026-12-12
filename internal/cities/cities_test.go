package cities

import (
	"slices"
	"testing"
)

func TestSearchStaysInsideTheCountry(t *testing.T) {
	got := Search("IN", "pu", 4)
	if len(got) != 4 || got[0] != "Pune" {
		t.Fatalf(`Search("IN", "pu") = %v, want four cities with Pune first`, got)
	}
	if got := Search("IN", "london", 5); len(got) != 0 {
		t.Errorf(`Search("IN", "london") = %v, want none: London is not in India`, got)
	}
	if got := Search("GB", "LOND", 5); !slices.Contains(got, "London") {
		t.Errorf(`Search("GB", "LOND") = %v, want London: case does not matter`, got)
	}
	if got := Search("", "pu", 5); len(got) != 0 {
		t.Errorf("an unknown country found %v", got)
	}
}

func TestSearchIgnoresAccents(t *testing.T) {
	if got := Search("BR", "sao pau", 3); !slices.Contains(got, "São Paulo") {
		t.Errorf(`Search("BR", "sao pau") = %v, want São Paulo`, got)
	}
	if got := Search("BR", "são pau", 3); !slices.Contains(got, "São Paulo") {
		t.Errorf(`Search("BR", "são pau") = %v, want São Paulo`, got)
	}
}

func TestEmptySearchIsTheBiggestCities(t *testing.T) {
	got := Search("US", "", 3)
	if len(got) != 3 || got[0] != "New York City" {
		t.Errorf(`Search("US", "") = %v, want three with New York City first`, got)
	}
}

func TestHas(t *testing.T) {
	for _, tc := range []struct {
		country, name string
		want          bool
	}{
		{"IN", "Pune", true},
		{"US", "Pune", false},
		{"IN", "pune", false}, // only a name Search hands out
		{"", "Pune", false},
		{"IN", "", false},
	} {
		if got := Has(tc.country, tc.name); got != tc.want {
			t.Errorf("Has(%q, %q) = %v, want %v", tc.country, tc.name, got, tc.want)
		}
	}
}

func BenchmarkSearch(b *testing.B) {
	byCountry()
	for b.Loop() {
		Search("IN", "zzz", 8) // the worst case: the whole country, no match
	}
}
