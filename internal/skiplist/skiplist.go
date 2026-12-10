package skiplist

import (
	"bytes"
	"errors"
	"math"
	"math/rand"
	"sync"
	"time"

	"github.com/Fadil-Tao/el-lsm/internal/entry"
)

const (
	MAX_L = 32 // max level 
	Probability = 0.5 // probability chance
)

var (
	ErrInsufficientValue = errors.New("value can't be empty")
)

type Node struct {
	Value entry.Entry
	levels []Level  //slice of level
}

type Level struct {
	next *Node 
}

type SkipList struct {
	Head *Node 
	height  int
	length int // lenght of entries, how many nodes are there
	mu sync.RWMutex
	size int // how many bytes are entries 
}

func NewNode(level int , val entry.Entry) *Node{
	node :=  &Node{Value: val, levels: make([]Level, level)}	
	return node
}

func NewSkiplist() *SkipList{
	return &SkipList{
		Head: NewNode(MAX_L, entry.Entry{}),
		height: 1,
		length: 0,
	}
}

func (sl *SkipList) generateLevel() int {
	level := 1
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	for rng.Float64() <  Probability && level < MAX_L {
		level++
	}

	return level
}

func (sl *SkipList) Put(value entry.Entry){
	sl.mu.Lock()
	defer sl.mu.Unlock()

	prev := make([]*Node, MAX_L)
	for i:= range prev {
		prev[i] = sl.Head
	}

	curr := sl.Head

	for i := sl.height - 1; i >= 0;i-- {
		for curr.levels[i].next != nil && curr.levels[i].next.Value.Compare(value) < 0 {
			curr = curr.levels[i].next 
		}
		prev[i] = curr
	}

	// same key and same timestamp, replace
	if existing := prev[0].levels[0].next; existing != nil && existing.Value.Compare(value) == 0 {
		sl.size -= existing.Value.Size()
		existing.Value = value 
		sl.size += value.Size()
		return
	}
	
	level := sl.generateLevel()
	if level > sl.height {
		sl.height = level 
	}
	node := NewNode(level, value)

	for i := 0; i < level; i++ {
		node.levels[i].next = prev[i].levels[i].next
		prev[i].levels[i].next = node
	}

	sl.length++
	sl.size += value.Size()
}

func (sl *SkipList) Get(key []byte) (entry.Entry, bool){
	sl.mu.RLock()
	defer sl.mu.RUnlock()

	probe := entry.Entry{
		Key:  key,
		Timestamp:  math.MaxUint64,
	}

	curr := sl.Head
	for i := sl.height - 1; i >= 0; i-- {
		for curr.levels[i].next != nil && curr.levels[i].next.Value.Compare(probe) < 0 {
			curr = curr.levels[i].next 
		}
	}
	candidate := curr.levels[0].next
	if candidate != nil &&  bytes.Equal(candidate.Value.Key, key)  {
		return candidate.Value, true 
	}

	return entry.Entry{}, false
}

func (sl *SkipList) List() []entry.Entry{
	sl.mu.RLock() 
	defer sl.mu.RUnlock()
	
	var entries []entry.Entry

	curr := sl.Head.levels[0]
	for curr.next != nil{
		entries = append(entries, curr.next.Value)
		curr = curr.next.levels[0]
	}
	return entries
}

func (sl *SkipList) Size() int {
	return sl.size
}

func (sl *SkipList) Length() int {
	return sl.length
}
