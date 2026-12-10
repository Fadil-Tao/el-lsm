package skiplist

import (
	"bytes"
	"fmt"
	"math/rand"
	"sync"
	"testing"

	"github.com/Fadil-Tao/el-lsm/internal/entry"
)

func ent(key string, ts uint64, val string) entry.Entry {
	return entry.Entry{Key: []byte(key), Value: []byte(val), Timestamp: ts, Kind: entry.KindValue}
}

// walk returns every entry on level 0, in list order.
func walk(sl *SkipList) []entry.Entry {
	var out []entry.Entry
	for n := sl.Head.levels[0].next; n != nil; n = n.levels[0].next {
		out = append(out, n.Value)
	}
	return out
}

func TestGetEmpty(t *testing.T) {
	sl := NewSkiplist()
	if _, found := sl.Get([]byte("cat")); found {
		t.Fatal("found a key in an empty list")
	}
}

func TestPutThenGet(t *testing.T) {
	sl := NewSkiplist()
	sl.Put(ent("cat", 1, "meow"))

	got, found := sl.Get([]byte("cat"))
	if !found {
		t.Fatal("cat not found")
	}
	if string(got.Value) != "meow" {
		t.Fatalf("value = %q, want %q", got.Value, "meow")
	}
}

// The search lands on the next key; Get must not return it.
func TestGetMissingKeyBetweenOthers(t *testing.T) {
	sl := NewSkiplist()
	sl.Put(ent("apple", 1, "a"))
	sl.Put(ent("dog", 2, "d"))

	if got, found := sl.Get([]byte("cat")); found {
		t.Fatalf("Get(cat) returned %q, want not found", got.Key)
	}
}

func TestGetReturnsNewestVersion(t *testing.T) {
	sl := NewSkiplist()
	sl.Put(ent("cat", 7, "old"))
	sl.Put(ent("cat", 12, "newest"))
	sl.Put(ent("cat", 3, "oldest"))

	got, found := sl.Get([]byte("cat"))
	if !found || got.Timestamp != 12 || string(got.Value) != "newest" {
		t.Fatalf("got ts=%d value=%q found=%v, want ts=12 value=newest", got.Timestamp, got.Value, found)
	}
	if sl.Length() != 3 {
		t.Fatalf("length = %d, want 3 (all versions kept)", sl.Length())
	}
}

func TestGetReturnsTombstone(t *testing.T) {
	sl := NewSkiplist()
	sl.Put(ent("cat", 1, "meow"))
	sl.Put(entry.Entry{Key: []byte("cat"), Timestamp: 2, Kind: entry.KindTombstone})

	got, found := sl.Get([]byte("cat"))
	if !found || got.Kind != entry.KindTombstone {
		t.Fatalf("got kind=%v found=%v, want tombstone found", got.Kind, found)
	}
}

func TestPutKeepsOrder(t *testing.T) {
	sl := NewSkiplist()
	rng := rand.New(rand.NewSource(1))

	const n = 2000
	for i := 0; i < n; i++ {
		key := fmt.Sprintf("k%04d", rng.Intn(500)) // repeated keys on purpose
		sl.Put(ent(key, uint64(i+1), "v"))          // unique timestamps
	}

	all := walk(sl)
	if len(all) != n {
		t.Fatalf("walked %d entries, want %d", len(all), n)
	}
	for i := 1; i < len(all); i++ {
		if all[i-1].Compare(all[i]) >= 0 {
			t.Fatalf("out of order at %d: %s@%d then %s@%d",
				i, all[i-1].Key, all[i-1].Timestamp, all[i].Key, all[i].Timestamp)
		}
	}
}

func TestPutReplacesSameKeyAndTimestamp(t *testing.T) {
	sl := NewSkiplist()
	sl.Put(ent("cat", 5, "first"))
	sl.Put(ent("cat", 5, "second"))

	if sl.Length() != 1 {
		t.Fatalf("length = %d, want 1", sl.Length())
	}
	got, _ := sl.Get([]byte("cat"))
	if !bytes.Equal(got.Value, []byte("second")) {
		t.Fatalf("value = %q, want %q", got.Value, "second")
	}
}

func TestSizeTracksBytes(t *testing.T) {
	sl := NewSkiplist()
	sl.Put(ent("cat", 1, "meow")) // 17 + 3 + 4 = 24
	sl.Put(ent("dog", 2, "woof")) // 17 + 3 + 4 = 24

	if sl.Size() != 48 {
		t.Fatalf("size = %d, want 48 bytes", sl.Size())
	}
}

// Run with: go test -race ./...
func TestConcurrentPutGet(t *testing.T) {
	sl := NewSkiplist()
	var wg sync.WaitGroup

	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				key := fmt.Sprintf("w%d-k%d", w, i)
				sl.Put(ent(key, uint64(w*1000+i+1), "v"))
				sl.Get([]byte(key))
			}
		}(w)
	}
	wg.Wait()

	if sl.Length() != 800 {
		t.Fatalf("length = %d, want 800", sl.Length())
	}
}
func TestListOK(t *testing.T) {
	sl := NewSkiplist()
	sl.Put(ent("dog", 1, "d"))
	sl.Put(ent("apple", 2, "a"))
	sl.Put(ent("cat", 3, "c"))

	got := sl.List()
	wantKeys := []string{"apple", "cat", "dog"}
	if len(got) != len(wantKeys) {
		t.Fatalf("len = %d, want %d", len(got), len(wantKeys))
	}
	for i, k := range wantKeys {
		if string(got[i].Key) != k {
			t.Fatalf("got[%d].Key = %q, want %q", i, got[i].Key, k)
		}
	}
}
