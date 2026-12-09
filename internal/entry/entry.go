package entry

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
)

type Kind uint8

const headerSize = 17 

var (
	ErrTruncated = errors.New("entry: truncated")
	ErrCorrupt = errors.New("entry: corrupted")
)

const (
	KindValue Kind = iota
	KindTombstone 
)

type Entry struct {
	Key []byte
	Value []byte
	Timestamp uint64
	Kind Kind 
}


//  +-----------+-------------+-------------+-------+-----------+---------------+
// |  key len  |     key     |  timestamp  | kind  |  val len  |     value     |
// +-----------+-------------+-------------+-------+-----------+---------------+
// |   4 B     |  key len B  |    8 B      |  1 B  |   4 B     |  val len B    |
// |  uint32   |   bytes     |   uint64    | uint8 |  uint32   |    bytes      |
// +-----------+-------------+-------------+-------+-----------+---------------+

func (e Entry) Encode() []byte { 
	keyLen := len(e.Key)
	valLen := len(e.Value)

	b := make([]byte , 4+keyLen+8+1+4+valLen)

	binary.BigEndian.PutUint32(b[0:4], uint32(keyLen))
	copy(b[4:4+keyLen] , e.Key)
	binary.BigEndian.PutUint64(b[4+keyLen:12+keyLen],e.Timestamp)
	b[12+keyLen] = byte(e.Kind)
	binary.BigEndian.PutUint32(b[13+keyLen:17+keyLen], uint32(valLen))	
	copy(b[17+keyLen:], e.Value)
	return b
}

func Decode(b []byte) (Entry, int, error) {
	if len(b) < headerSize {
		return Entry{}, 0, fmt.Errorf("%w: need %d header bytes, have %d",
			ErrTruncated, headerSize, len(b))
	}

	kl := int(binary.BigEndian.Uint32(b[0:4]))

	if len(b) < headerSize+kl {
		return Entry{}, 0, fmt.Errorf("%w: need %d bytes for key, have %d",
			ErrTruncated, headerSize+kl, len(b))
	}

	ts := binary.BigEndian.Uint64(b[4+kl : 12+kl])

	kind := Kind(b[12+kl])
	if kind != KindValue && kind != KindTombstone {
		return Entry{}, 0, fmt.Errorf("%w: unknown kind %d", ErrCorrupt, kind)
	}

	vl := int(binary.BigEndian.Uint32(b[13+kl : 17+kl]))

	total := headerSize + kl + vl
	if len(b) < total {
		return Entry{}, 0, fmt.Errorf("%w: need %d bytes for value, have %d",
			ErrTruncated, total, len(b))
	}

	k := make([]byte, kl)
	copy(k, b[4:4+kl])

	v := make([]byte, vl)
	copy(v, b[17+kl:total])

	return Entry{
		Key:       k,
		Value:     v,
		Timestamp: ts,
		Kind:      kind,
	}, total, nil
}

// 0 is equal
// -1 if a < b, and +1 if a > b. 
func (e Entry) Compare(other Entry) int {
	if c:= bytes.Compare(e.Key, other.Key); c != 0 {
		return c
	}
	return cmp.Compare(other.Timestamp, e.Timestamp)
}

func (e Entry) Size() int {
	return headerSize + len(e.Key) + len(e.Value)
}