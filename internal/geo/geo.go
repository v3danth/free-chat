// Package geo maps a client IP to an ISO 3166-1 alpha-2 country code using a
// local MaxMind-format database (e.g. DB-IP "IP to Country Lite"), so no
// request ever leaves the server.
package geo

import (
	"fmt"
	"net/netip"
	"strings"

	"github.com/oschwald/maxminddb-golang/v2"
)

type Locator interface {
	// Country returns "" when the country is unknown.
	Country(ip string) string
	// Place returns an empty Place when the location is unknown.
	Place(ip string) Place
}

// None is used when no database is configured.
type None struct{}

func (None) Country(string) string { return "" }
func (None) Place(string) Place    { return Place{} }

type DB struct {
	r *maxminddb.Reader
}

func Open(path string) (*DB, error) {
	r, err := maxminddb.Open(path)
	if err != nil {
		return nil, err
	}
	return &DB{r: r}, nil
}

func (d *DB) Close() error { return d.r.Close() }

// Place is where an address is, as far as the database knows: enough to
// put someone in their country's and their city's room.
type Place struct {
	Country     string // ISO 3166-1 alpha-2; "" when unknown
	CountryName string // in English
	City        string // in English; "" when unknown, or with a country-only database
}

// Place looks up ip in the database, which may be a country one (DB-IP
// "IP to Country Lite", no city) or a city one ("IP to City Lite").
func (d *DB) Place(ip string) Place {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return Place{}
	}
	var rec struct {
		Country struct {
			ISOCode string            `maxminddb:"iso_code"`
			Names   map[string]string `maxminddb:"names"`
		} `maxminddb:"country"`
		City struct {
			Names map[string]string `maxminddb:"names"`
		} `maxminddb:"city"`
	}
	if err := d.r.Lookup(addr.Unmap()).Decode(&rec); err != nil || len(rec.Country.ISOCode) != 2 {
		return Place{}
	}
	return Place{Country: rec.Country.ISOCode, CountryName: rec.Country.Names["en"], City: rec.City.Names["en"]}
}

func (d *DB) Country(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ""
	}
	var rec struct {
		Country struct {
			ISOCode string `maxminddb:"iso_code"`
		} `maxminddb:"country"`
	}
	if err := d.r.Lookup(addr.Unmap()).Decode(&rec); err != nil || len(rec.Country.ISOCode) != 2 {
		return ""
	}
	return rec.Country.ISOCode
}

// ParseLocalPlace reads the DEV_PLACE setting: "IN/India/Mumbai", or
// "IN/India" for a place with no city. Empty is no place.
func ParseLocalPlace(s string) (Place, error) {
	if s == "" {
		return Place{}, nil
	}
	parts := strings.Split(s, "/")
	if len(parts) < 2 || len(parts) > 3 || len(parts[0]) != 2 || parts[1] == "" {
		return Place{}, fmt.Errorf("place %q: want CODE/Country/City, like IN/India/Mumbai", s)
	}
	p := Place{Country: parts[0], CountryName: parts[1]}
	if len(parts) == 3 {
		p.City = parts[2]
	}
	return p, nil
}

// WithLocalPlace is find, except that this machine's own addresses and
// private networks are at local. No database knows those, so without it
// nothing that depends on a place (city rooms, picking a city) can be
// tried on a laptop. A public address is never touched.
func WithLocalPlace(local Place, find func(ip string) Place) func(ip string) Place {
	if local.Country == "" {
		return find
	}
	return func(ip string) Place {
		if addr, err := netip.ParseAddr(ip); err == nil && (addr.IsLoopback() || addr.IsPrivate()) {
			return local
		}
		return find(ip)
	}
}
