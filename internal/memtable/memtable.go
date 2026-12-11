package memtable

import (
	"bytes"
	"errors"

	"github.com/Fadil-Tao/el-lsm/internal/entry"
	"github.com/Fadil-Tao/el-lsm/internal/skiplist"
)

type MemTable struct { 
	limit int
	frozen bool
	skiplist *skiplist.SkipList
}

var ErrFrozen = errors.New("memtable: frozen")

func NewMemTable(limit int) *MemTable{
	return &MemTable{
		limit: limit,
		frozen: false,
		skiplist: skiplist.NewSkiplist(),
	}
}

func (mt *MemTable) Get(v []byte) (entry.Entry, bool){
	return mt.skiplist.Get(v)
}

func (mt *MemTable) Put(key, value []byte, timestamp uint64)error{
	if mt.frozen {
		return ErrFrozen
	}
	k := bytes.Clone(key)
	v := bytes.Clone(value)

	mt.skiplist.Put(entry.Entry{
		Key: k,
		Value: v,
		Timestamp: timestamp,
		Kind: entry.KindValue,
	})

	return nil 	
}

func (mt *MemTable) Delete(key []byte, ts uint64) error{
	if mt.frozen {
		return ErrFrozen
	}
	
	k := bytes.Clone(key) 

	mt.skiplist.Put(entry.Entry{
		Key: k,
		Timestamp: ts,
		Kind: entry.KindTombstone,
	})

	return nil
}

func (mt *MemTable) Freeze(){
	mt.frozen = true	
}

func (mt *MemTable) IsFull() bool{
	return mt.skiplist.Size() >= mt.limit
}

func (mt *MemTable) ListEntries() []entry.Entry {
	return mt.skiplist.List()
}