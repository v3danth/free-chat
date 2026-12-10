package device

import (
	"context"
	"fmt"
	"maps"
	"testing"
	"time"

	"github.com/v3danth/free-chat/internal/database/dbtest"
)

// BenchmarkMatch is the device check every arrival pays, against 2,000
// running bans, with and without the render print (finding F129): the
// render clause must stay an index lookup, not a scan.
func BenchmarkMatch(b *testing.B) {
	ctx := context.Background()
	db := dbtest.Open(b)
	r := NewRepository(db)
	for i := range 2000 {
		u := dbtest.Guest(b, db, fmt.Sprintf("banned%d", i), 0)
		s := ParseSignals(testHash, fmt.Sprintf("browser-%016d", i), fmt.Sprintf("%064x", i))
		maps.Copy(s, ParseParts(testHash, fmt.Sprintf("%064x.%064x.%064x.%064x", i, i+1, i+2, i+3)))
		if err := r.Seen(ctx, u, s); err != nil {
			b.Fatal(err)
		}
		if err := r.Ban(ctx, u, "banned", testHash("ip:x"), ModeratorTerms(time.Now().Add(time.Hour), time.Now())); err != nil {
			b.Fatal(err)
		}
	}
	arrival := func(render bool) Signals {
		parts := fmt.Sprintf("%064x.%064x.%064x", 999999, 1000000, 1000001)
		if render {
			parts += fmt.Sprintf(".%064x", 1000002)
		}
		s := ParseSignals(testHash, "browser-new-0000000", fmt.Sprintf("%064x", 999999))
		maps.Copy(s, ParseParts(testHash, parts))
		return s
	}
	for _, render := range []bool{false, true} {
		s := arrival(render)
		b.Run(fmt.Sprintf("render=%v", render), func(b *testing.B) {
			for b.Loop() {
				if _, found, err := r.Match(ctx, 0, s, testHash("ip:y")); err != nil || found {
					b.Fatal(found, err)
				}
			}
		})
	}
}
