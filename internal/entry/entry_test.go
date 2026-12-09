package entry_test

import (
	"bytes"
	"sort"
	"testing"

	"github.com/Fadil-Tao/el-lsm/internal/entry"
)

func TestEntryEncode(t *testing.T) {
	e := entry.Entry{
		Key:       []byte("foo"),
		Timestamp: 42,
		Kind:      1,
		Value:     []byte("bar"),
	}

	want := []byte{
		0x00, 0x00, 0x00, 0x03, // key len = 3
		'f', 'o', 'o', // key
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x2A, // timestamp = 42
		0x01,                   // kind = 1
		0x00, 0x00, 0x00, 0x03, // val len = 3
		'b', 'a', 'r', // value
	}

	got := e.Encode()

	if !bytes.Equal(got, want) {
		t.Fatalf("Encode() mismatch\n got: % x\nwant: % x", got, want)
	}
}

func TestDecode(t *testing.T) {
	input := []byte{
		0x00, 0x00, 0x00, 0x03, // key len = 3
		'f', 'o', 'o', // key
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x2A, // timestamp = 42
		0x01,                   // kind = 1
		0x00, 0x00, 0x00, 0x03, // val len = 3
		'b', 'a', 'r', // value
		0xFF, 0xFF, // trailing bytes from the next entry: must not be consumed
	}

	got, n, err := entry.Decode(input)
	if err != nil {
		t.Fatalf("Decode() returned error: %v", err)
	}

	if n != 23 {
		t.Errorf("size = %d, want 23", n)
	}
	if !bytes.Equal(got.Key, []byte("foo")) {
		t.Errorf("Key = %q, want %q", got.Key, "foo")
	}
	if got.Timestamp != 42 {
		t.Errorf("Timestamp = %d, want 42", got.Timestamp)
	}
	if got.Kind != entry.Kind(1) {
		t.Errorf("Kind = %d, want 1", got.Kind)
	}
	if !bytes.Equal(got.Value, []byte("bar")) {
		t.Errorf("Value = %q, want %q", got.Value, "bar")
	}
}

func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	default:
		return 0
	}
}

func e(key string, ts uint64) entry.Entry {
	return entry.Entry{Key: []byte(key), Timestamp: ts, Kind: entry.KindValue}
}

func TestEntryCompare(t *testing.T) {
	tests := []struct {
		name string
		a, b entry.Entry
		want int
	}{
		{"different keys, a first", e("apple", 4), e("cat", 9), -1},
		{"different keys, b first", e("cat", 9), e("apple", 4), 1},
		{"key wins over timestamp", e("apple", 1), e("cat", 100), -1},

		{"same key, a newer", e("cat", 12), e("cat", 7), -1},
		{"same key, a older", e("cat", 7), e("cat", 12), 1},
		{"same key, same ts", e("cat", 7), e("cat", 7), 0},

		{"prefix sorts first", e("app", 5), e("apple", 5), -1},
		{"empty key sorts first", e("", 5), e("a", 5), -1},
		{"uppercase before lowercase", e("Zebra", 1), e("apple", 1), -1},

		{"large timestamps", e("k", 1<<63), e("k", 1<<63-1), -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := sign(tt.a.Compare(tt.b))
			if got != tt.want {
				t.Fatalf("Compare(%q@%d, %q@%d) = %d, want %d",
					tt.a.Key, tt.a.Timestamp, tt.b.Key, tt.b.Timestamp, got, tt.want)
			}
		})
	}
}

// Kind and value must not affect ordering.
func TestEntryCompareIgnoresKindAndValue(t *testing.T) {
	a := entry.Entry{Key: []byte("cat"), Timestamp: 7, Kind: entry.KindValue, Value: []byte("meow")}
	b := entry.Entry{Key: []byte("cat"), Timestamp: 7, Kind: entry.KindTombstone}

	if got := sign(a.Compare(b)); got != 0 {
		t.Fatalf("Compare ignored-fields case = %d, want 0", got)
	}
}

// Sorting a shuffled list with Compare must give the expected order.
func TestEntryCompareSorts(t *testing.T) {
	want := []entry.Entry{
		e("apple", 9),
		e("apple", 4),
		e("cat", 12),
		e("cat", 7),
		e("dog", 3),
	}

	got := []entry.Entry{want[3], want[0], want[4], want[2], want[1]}
	sort.Slice(got, func(i, j int) bool { return got[i].Compare(got[j]) < 0 })

	for i := range want {
		if string(got[i].Key) != string(want[i].Key) || got[i].Timestamp != want[i].Timestamp {
			t.Fatalf("position %d: got %q@%d, want %q@%d",
				i, got[i].Key, got[i].Timestamp, want[i].Key, want[i].Timestamp)
		}
	}
}