package sizebench

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"

	"github.com/v3danth/free-chat/internal/ratelimit"
)

var (
	sinkBytes []byte
	sinkInt   int
)

// Go hands out memory in fixed sizes, so B/op is the size Go really gave.
// A power of 2 is always one of them; one byte over is the next size up.
func BenchmarkBufferSize(b *testing.B) {
	for _, n := range []int{1000, 1024, 1025, 4000, 4096, 4097, 16000, 16384, 16385, 32768, 32769, 33000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				sinkBytes = make([]byte, n)
			}
		})
	}
}

// A queue read by position wraps with a mask when its size is a power of
// 2 and with a division otherwise. The sizes are variables, as a size from
// the environment would be.
func BenchmarkQueueWrap(b *testing.B) {
	for _, size := range []int{250, 256, 2000, 2048} {
		ring := make([]int, size)
		isPow2 := size&(size-1) == 0
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			mask, at, sum := size-1, 0, 0
			for b.Loop() {
				if isPow2 {
					at = (at + 1) & mask
				} else {
					at = (at + 1) % size
				}
				sum += ring[at]
			}
			sinkInt = sum
		})
	}
}

// A limit is only compared against, so its value changes nothing.
func BenchmarkLimitValue(b *testing.B) {
	for _, rate := range []int{30, 32, 16000, 16384} {
		l := ratelimit.New(ratelimit.Config{Rate: rate, Window: time.Minute})
		b.Run(fmt.Sprint(rate), func(b *testing.B) {
			b.ReportAllocs()
			var id uint64
			for b.Loop() {
				id++
				l.Allow(id & 1023)
			}
		})
	}
}

const rowCount = 50_000

// rowShapes are the same people stored as they are, and padded so every
// row is the same size (name to 32 bytes, about to 140, city to 40).
var rowShapes = []struct {
	name string
	pad  func(s string, width int) string
}{
	{"as-is", func(s string, _ int) string { return s }},
	{"fixed", func(s string, width int) string { return s + strings.Repeat(" ", width-len(s)) }},
}

func peopleDB(b *testing.B, pageSize int, pad func(string, int) string) (*sql.DB, string) {
	b.Helper()
	path := filepath.Join(b.TempDir(), "people.db")
	db, err := sql.Open("sqlite3", "file:"+path+"?_synchronous=NORMAL")
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	// The page size is fixed once the file is in WAL mode, so it comes first.
	mustExec(b, db, fmt.Sprintf(`PRAGMA page_size = %d`, pageSize))
	mustExec(b, db, `PRAGMA journal_mode = WAL`)
	mustExec(b, db, `CREATE TABLE people (id INTEGER PRIMARY KEY, name TEXT NOT NULL, about TEXT NOT NULL, city TEXT NOT NULL, age INTEGER NOT NULL)`)
	tx, err := db.Begin()
	if err != nil {
		b.Fatal(err)
	}
	insert, err := tx.Prepare(`INSERT INTO people (id, name, about, city, age) VALUES (?, ?, ?, ?, ?)`)
	if err != nil {
		b.Fatal(err)
	}
	for i := 1; i <= rowCount; i++ {
		name := pad(fmt.Sprintf("night_owl_%d", i), 32)
		about := pad("here to talk, see where it goes", 140)
		if _, err := insert.Exec(i, name, about, pad("Pune", 40), 18+i%40); err != nil {
			b.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		b.Fatal(err)
	}
	mustExec(b, db, `PRAGMA wal_checkpoint(TRUNCATE)`)
	var got int
	if err := db.QueryRow(`PRAGMA page_size`).Scan(&got); err != nil || got != pageSize {
		b.Fatalf("page size is %d, want %d (%v)", got, pageSize, err)
	}
	return db, path
}

func mustExec(b *testing.B, db *sql.DB, query string) {
	b.Helper()
	if _, err := db.Exec(query); err != nil {
		b.Fatalf("%s: %v", query, err)
	}
}

func reportFileSize(b *testing.B, path string) {
	b.Helper()
	st, err := os.Stat(path)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportMetric(float64(st.Size())/rowCount, "disk-B/row")
}

// SQLite stores each value in the bytes it needs. Padding every row to one
// size makes the file bigger, so fewer rows fit on a page.
func BenchmarkRowShapeRead(b *testing.B) {
	for _, shape := range rowShapes {
		b.Run(shape.name, func(b *testing.B) {
			db, path := peopleDB(b, 4096, shape.pad)
			byID, err := db.Prepare(`SELECT name, about, city, age FROM people WHERE id = ?`)
			if err != nil {
				b.Fatal(err)
			}
			var name, about, city string
			var age, id int
			for b.Loop() {
				id = id%rowCount + 1
				if err := byID.QueryRow(id).Scan(&name, &about, &city, &age); err != nil {
					b.Fatal(err)
				}
			}
			reportFileSize(b, path)
		})
	}
}

func BenchmarkRowShapeScan(b *testing.B) {
	for _, shape := range rowShapes {
		b.Run(shape.name, func(b *testing.B) {
			db, _ := peopleDB(b, 4096, shape.pad)
			var total int
			for b.Loop() {
				if err := db.QueryRow(`SELECT sum(length(name) + age) FROM people`).Scan(&total); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// The page size is the one power of 2 SQLite cares about, and it refuses
// anything else. 4,096 is its default and the disk's block.
func BenchmarkPageSizeRead(b *testing.B) {
	for _, pageSize := range []int{1024, 4096, 16384, 65536} {
		b.Run(fmt.Sprint(pageSize), func(b *testing.B) {
			db, path := peopleDB(b, pageSize, rowShapes[0].pad)
			byID, err := db.Prepare(`SELECT name, about, city, age FROM people WHERE id = ?`)
			if err != nil {
				b.Fatal(err)
			}
			var name, about, city string
			var age, id int
			for b.Loop() {
				id = (id*7919+1)%rowCount + 1
				if err := byID.QueryRow(id).Scan(&name, &about, &city, &age); err != nil {
					b.Fatal(err)
				}
			}
			reportFileSize(b, path)
		})
	}
}

// SQLite keeps a page size that is not a power of 2 from ever being set.
func TestSQLiteIgnoresAPageSizeThatIsNotAPowerOfTwo(t *testing.T) {
	db, err := sql.Open("sqlite3", "file:"+filepath.Join(t.TempDir(), "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA page_size = 5000; CREATE TABLE t (x)`); err != nil {
		t.Fatal(err)
	}
	var got int
	if err := db.QueryRow(`PRAGMA page_size`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != 4096 {
		t.Fatalf("page size is %d after asking for 5000, want the default 4096", got)
	}
}
