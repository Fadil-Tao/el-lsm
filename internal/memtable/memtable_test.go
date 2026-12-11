package memtable

import (
	"errors"
	"testing"

	"github.com/Fadil-Tao/el-lsm/internal/entry"
)

func TestPutThenGet(t *testing.T) {
	mt := NewMemTable(1000)
	if err := mt.Put([]byte("cat"), []byte("meow"), 1); err != nil {
		t.Fatal(err)
	}

	got, found := mt.Get([]byte("cat"))
	if !found || string(got.Value) != "meow" {
		t.Fatalf("got value=%q found=%v, want meow found", got.Value, found)
	}
	if got.Kind != entry.KindValue {
		t.Fatalf("kind = %v, want KindValue", got.Kind)
	}
}

func TestDeleteThenGet(t *testing.T) {
	mt := NewMemTable(1000)
	if err := mt.Delete([]byte("cat"), 1); err != nil {
		t.Fatal(err)
	}

	got, found := mt.Get([]byte("cat"))
	if !found {
		t.Fatal("tombstone not found")
	}
	if got.Kind != entry.KindTombstone {
		t.Fatalf("kind = %v, want KindTombstone", got.Kind)
	}
}

func TestPutThenNewerDeleteReturnsTombstone(t *testing.T) {
	mt := NewMemTable(1000)
	mt.Put([]byte("cat"), []byte("meow"), 1)
	mt.Delete([]byte("cat"), 2)

	got, found := mt.Get([]byte("cat"))
	if !found || got.Kind != entry.KindTombstone || got.Timestamp != 2 {
		t.Fatalf("got kind=%v ts=%d found=%v, want tombstone ts=2", got.Kind, got.Timestamp, found)
	}
}

func TestGetMissingKey(t *testing.T) {
	mt := NewMemTable(1000)
	mt.Put([]byte("apple"), []byte("a"), 1)
	mt.Put([]byte("dog"), []byte("d"), 2)

	if got, found := mt.Get([]byte("cat")); found {
		t.Fatalf("Get(cat) returned %q, want not found", got.Key)
	}
}

func TestIsFull(t *testing.T) {
	mt := NewMemTable(50)

	// each entry: 17 header + 3 key + 4 value = 24 bytes
	mt.Put([]byte("cat"), []byte("meow"), 1)
	if mt.IsFull() {
		t.Fatal("full after 24 bytes, limit 50")
	}
	mt.Put([]byte("dog"), []byte("woof"), 2)
	if mt.IsFull() {
		t.Fatal("full after 48 bytes, limit 50")
	}
	mt.Put([]byte("cow"), []byte("moo!"), 3)
	if !mt.IsFull() {
		t.Fatal("not full after 72 bytes, limit 50")
	}
}

func TestFreezeRejectsPut(t *testing.T) {
	mt := NewMemTable(1000)
	mt.Freeze()

	err := mt.Put([]byte("cat"), []byte("meow"), 1)
	if !errors.Is(err, ErrFrozen) {
		t.Fatalf("err = %v, want ErrFrozen", err)
	}
	if got := mt.ListEntries(); len(got) != 0 {
		t.Fatalf("%d entries after frozen Put, want 0", len(got))
	}
}

func TestCallerBufferReuse(t *testing.T) {
	mt := NewMemTable(1000)

	key := []byte("cat")
	val := []byte("meow")
	mt.Put(key, val, 1)

	copy(key, "dog")
	copy(val, "woof")

	got, found := mt.Get([]byte("cat"))
	if !found || string(got.Key) != "cat" || string(got.Value) != "meow" {
		t.Fatalf("got key=%q value=%q found=%v, want original cat/meow", got.Key, got.Value, found)
	}
}

func TestListEntriesSortedAllVersions(t *testing.T) {
	mt := NewMemTable(1000)
	mt.Put([]byte("dog"), []byte("d"), 1)
	mt.Put([]byte("cat"), []byte("c1"), 2)
	mt.Put([]byte("apple"), []byte("a"), 3)
	mt.Put([]byte("cat"), []byte("c2"), 4)

	all := mt.ListEntries()
	if len(all) != 4 {
		t.Fatalf("len = %d, want 4 (all versions)", len(all))
	}
	for i := 1; i < len(all); i++ {
		if all[i-1].Compare(all[i]) >= 0 {
			t.Fatalf("out of order at %d: %s@%d then %s@%d",
				i, all[i-1].Key, all[i-1].Timestamp, all[i].Key, all[i].Timestamp)
		}
	}
}
