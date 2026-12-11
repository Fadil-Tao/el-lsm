package sstable

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Fadil-Tao/el-lsm/internal/entry"
)

func val(key string, ts uint64, v string) entry.Entry {
	return entry.Entry{Key: []byte(key), Value: []byte(v), Timestamp: ts, Kind: entry.KindValue}
}

func tomb(key string, ts uint64) entry.Entry {
	return entry.Entry{Key: []byte(key), Timestamp: ts, Kind: entry.KindTombstone}
}

// The worked example: block size 50, five entries, 200-byte file.
func workedExample() []entry.Entry {
	return []entry.Entry{
		val("apple", 9, "red"),   // 25 B
		val("apple", 4, "green"), // 27 B -> block 0 = 52 B
		tomb("cat", 12),          // 20 B
		val("cat", 7, "meow"),    // 24 B
		val("dog", 5, "woof"),    // 24 B -> block 1 = 68 B
	}
}

func TestWriterWorkedExample(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.sst")

	w, err := NewWriter(path, 50)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range workedExample() {
		if err := w.Add(e); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}
	if err := w.Finish(); err != nil {
		t.Fatalf("Finish: %v", err)
	}

	if _, err := os.Stat(path + ".tmp"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf(".tmp file still exists (err=%v)", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 200 {
		t.Fatalf("file size = %d, want 200", len(data))
	}

	footer := data[len(data)-footerSize:]
	indexOffset := binary.BigEndian.Uint64(footer[0:8])
	indexLen := binary.BigEndian.Uint64(footer[8:16])
	gotMagic := binary.BigEndian.Uint64(footer[16:24])

	if indexOffset != 120 || indexLen != 56 || gotMagic != magic {
		t.Fatalf("footer = (%d, %d, %#x), want (120, 56, %#x)", indexOffset, indexLen, gotMagic, uint64(magic))
	}

	// Decode every entry from the data section and compare.
	want := workedExample()
	pos := 0
	for i := range want {
		e, n, err := entry.Decode(data[pos:indexOffset])
		if err != nil {
			t.Fatalf("decode entry %d: %v", i, err)
		}
		if e.Compare(want[i]) != 0 || string(e.Value) != string(want[i].Value) || e.Kind != want[i].Kind {
			t.Fatalf("entry %d = %q@%d, want %q@%d", i, e.Key, e.Timestamp, want[i].Key, want[i].Timestamp)
		}
		pos += n
	}
	if pos != int(indexOffset) {
		t.Fatalf("data section ended at %d, want %d", pos, indexOffset)
	}

	// Check the two index rows.
	index := data[indexOffset : indexOffset+indexLen]
	type row struct {
		key     string
		ts, off uint64
		length  uint32
	}
	wantRows := []row{
		{"apple", 9, 0, 52},
		{"cat", 12, 52, 68},
	}
	p := 0
	for i, wr := range wantRows {
		kl := int(binary.BigEndian.Uint32(index[p:]))
		p += 4
		key := string(index[p : p+kl])
		p += kl
		ts := binary.BigEndian.Uint64(index[p:])
		p += 8
		off := binary.BigEndian.Uint64(index[p:])
		p += 8
		length := binary.BigEndian.Uint32(index[p:])
		p += 4
		got := row{key, ts, off, length}
		if got != wr {
			t.Fatalf("index row %d = %+v, want %+v", i, got, wr)
		}
	}
}

func TestWriterOutOfOrder(t *testing.T) {
	w, err := NewWriter(filepath.Join(t.TempDir(), "t.sst"), 50)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Abort()

	if err := w.Add(val("dog", 1, "x")); err != nil {
		t.Fatal(err)
	}
	if err := w.Add(val("cat", 2, "y")); !errors.Is(err, ErrOutOfOrder) {
		t.Fatalf("err = %v, want ErrOutOfOrder", err)
	}
}

func TestWriterAddAfterFinish(t *testing.T) {
	w, err := NewWriter(filepath.Join(t.TempDir(), "t.sst"), 50)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Finish(); err != nil {
		t.Fatal(err)
	}
	if err := w.Add(val("cat", 1, "x")); !errors.Is(err, ErrFinished) {
		t.Fatalf("err = %v, want ErrFinished", err)
	}
}

func TestWriterAbortRemovesTemp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.sst")
	w, err := NewWriter(path, 50)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Add(val("cat", 1, "x")); err != nil {
		t.Fatal(err)
	}
	if err := w.Abort(); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{path, path + ".tmp"} {
		if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s exists after Abort", p)
		}
	}
}