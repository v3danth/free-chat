package geo

import (
	"os"
	"testing"
)

// Uses the downloaded database when present (make geoip); skipped otherwise.
func TestCountry(t *testing.T) {
	const path = "../../data/dbip-country-lite.mmdb"
	if _, err := os.Stat(path); err != nil {
		t.Skip("no GeoIP database; run make geoip")
	}
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	for ip, want := range map[string]string{
		"8.8.8.8":    "US",
		"1.1.1.1":    "AU",
		"49.204.0.1": "IN",
		"127.0.0.1":  "",
		"not an ip":  "",
	} {
		if got := db.Country(ip); got != want {
			t.Errorf("%s: got %q, want %q", ip, got, want)
		}
	}
	if got := db.Country("2001:4860::1"); len(got) != 2 {
		t.Errorf("IPv6: got %q, want a country code", got)
	}
}

func TestLocalPlaceIsOnlyForLocalAddresses(t *testing.T) {
	mumbai, err := ParseLocalPlace("IN/India/Mumbai")
	if err != nil || mumbai != (Place{Country: "IN", CountryName: "India", City: "Mumbai"}) {
		t.Fatalf("ParseLocalPlace = %+v, %v", mumbai, err)
	}
	abroad := Place{Country: "GB", CountryName: "United Kingdom", City: "London"}
	find := WithLocalPlace(mumbai, func(string) Place { return abroad })
	for ip, want := range map[string]Place{
		"127.0.0.1": mumbai, "10.4.5.7": mumbai, "192.168.1.9": mumbai, "::1": mumbai,
		"8.8.8.8": abroad, "not an ip": abroad,
	} {
		if got := find(ip); got != want {
			t.Errorf("%s is at %+v, want %+v", ip, got, want)
		}
	}
	if got := WithLocalPlace(Place{}, func(string) Place { return abroad })("127.0.0.1"); got != abroad {
		t.Errorf("with no local place, 127.0.0.1 is at %+v, want what the database says", got)
	}
}

func TestParseLocalPlace(t *testing.T) {
	if p, err := ParseLocalPlace("IN/India"); err != nil || p.City != "" || p.Country != "IN" {
		t.Errorf(`"IN/India" = %+v, %v`, p, err)
	}
	if p, err := ParseLocalPlace(""); err != nil || p != (Place{}) {
		t.Errorf(`"" = %+v, %v`, p, err)
	}
	for _, bad := range []string{"India", "IND/India/Mumbai", "IN//Mumbai", "IN/India/Mumbai/Bandra"} {
		if _, err := ParseLocalPlace(bad); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}
