package sstable

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"sort"

	"github.com/Fadil-Tao/el-lsm/internal/entry"
)

type indexRow struct {
	firstKey       []byte
	firstTimestamp uint64
	offset         uint64
	length         uint32
}

func (r indexRow) firstEntry() entry.Entry {
	return entry.Entry{
		Key:       r.firstKey,
		Timestamp: r.firstTimestamp,
	}
}

type Reader struct {
	f    *os.File
	rows []indexRow
}

func Open(path string) (*Reader, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}

	rows, err := load(f)
	if err != nil {
		f.Close()
		return nil, err
	}

	return &Reader{f: f, rows: rows}, nil
}

func load(f *os.File) ([]indexRow, error) {
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}

	size := info.Size()
	if size < footerSize {
		return nil, fmt.Errorf("%w: file is %d bytes, smaller than footer", ErrCorrupt, size)
	}

	footer := make([]byte, footerSize)
	if _, err := f.ReadAt(footer, size-footerSize); err != nil {
		return nil, err
	}

	indexOffset := int64(binary.BigEndian.Uint64(footer[0:8]))
	indexLength := int64(binary.BigEndian.Uint64(footer[8:16]))
	m := binary.BigEndian.Uint64(footer[16:24])

	if m != magic {
		return nil, ErrBadMagic
	}

	dataEnd := size - footerSize
	if indexOffset < 0 || indexLength < 0 || indexOffset > dataEnd || indexLength != dataEnd-indexOffset {
		return nil, fmt.Errorf("%w: footer says index at %d length %d, file is %d bytes",
			ErrCorrupt, indexOffset, indexLength, size)
	}

	index := make([]byte, indexLength)
	if _, err := f.ReadAt(index, indexOffset); err != nil {
		return nil, err
	}

	return parseIndex(index)
}

func parseIndex(index []byte) ([]indexRow, error) {
	var rows []indexRow
	pos := 0

	for pos < len(index) {
		if len(index)-pos < 4 {
			return nil, fmt.Errorf("%w: index row %d: missing key length", ErrCorrupt, len(rows))
		}
		kl := int(binary.BigEndian.Uint32(index[pos : pos+4]))
		pos += 4

		if len(index)-pos < kl {
			return nil, fmt.Errorf("%w: index row %d: key cut short", ErrCorrupt, len(rows))
		}
		key := bytes.Clone(index[pos : pos+kl])
		pos += kl

		if len(index)-pos < 20 {
			return nil, fmt.Errorf("%w: index row %d: numbers cut short", ErrCorrupt, len(rows))
		}
		timestamp := binary.BigEndian.Uint64(index[pos : pos+8])
		offset := binary.BigEndian.Uint64(index[pos+8 : pos+16])
		length := binary.BigEndian.Uint32(index[pos+16 : pos+20])
		pos += 20

		rows = append(rows, indexRow{
			firstKey:       key,
			firstTimestamp: timestamp,
			offset:         offset,
			length:         length,
		})
	}

	return rows, nil
}

func (r *Reader) Close() error {
	return r.f.Close()
}

func (r *Reader) readBlock(i int) ([]byte, error) {
	buf := make([]byte, r.rows[i].length)
	if _, err := r.f.ReadAt(buf, int64(r.rows[i].offset)); err != nil {
		return nil, err
	}
	return buf, nil
}

func (r *Reader) Get(key []byte) (entry.Entry, bool, error) {
	probe := entry.Entry{
		Key:       key,
		Timestamp: math.MaxUint64,
	}

	n := sort.Search(len(r.rows), func(i int) bool {
		return r.rows[i].firstEntry().Compare(probe) >= 0
	})

	start := n - 1
	if n == 0 {
		start = 0
	}

	for i := start; i < len(r.rows); i++ {
		block, err := r.readBlock(i)
		if err != nil {
			return entry.Entry{}, false, err
		}

		pos := 0
		for pos < len(block) {
			e, size, err := entry.Decode(block[pos:])
			if err != nil {
				return entry.Entry{}, false, fmt.Errorf("%w: block %d: %v", ErrCorrupt, i, err)
			}
			pos += size

			if e.Compare(probe) >= 0 {
				if bytes.Equal(e.Key, key) {
					return e, true, nil
				}
				return entry.Entry{}, false, nil
			}
		}
	}

	return entry.Entry{}, false, nil
}