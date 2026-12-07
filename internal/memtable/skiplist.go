package memtable

import (
	"bytes"
	"math/rand/v2"
)

const (
	// defaultMaxLevel caps the tower height of the Skip List.
	// With p = 0.25 and maxLevel = 16, it comfortably scales to millions of keys.
	defaultMaxLevel = 16

	// levelBranching defines the inverse probability (1/4 = 0.25) of promoting a node to the next level.
	levelBranching = 4

	// baseNodeOverhead estimates fixed struct + slice header overhead per Skip List node in bytes.
	baseNodeOverhead = 64

	// pointerSizeBytes is the size of a single forward pointer on 64-bit platforms.
	pointerSizeBytes = 8
)

type node struct {
	key     []byte
	value   []byte
	deleted bool
	forward []*node
}

// SkipList is an in-memory sorted MemTable backed by a probabilistic Skip List.
// It is not concurrency-safe on its own; callers (such as the storage engine) must synchronize access.
type SkipList struct {
	head     *node
	maxLevel int
	level    int
	count    int
	size     int64
	rng      *rand.Rand
}

// Ensure SkipList satisfies the MemTable contract at compile time.
var _ MemTable = (*SkipList)(nil)

// NewSkipList creates an empty Skip List MemTable with default parameters.
func NewSkipList() *SkipList {
	return newSkipListWithRand(
		defaultMaxLevel,
		rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())),
	)
}

func newSkipListWithRand(maxLevel int, rng *rand.Rand) *SkipList {
	if maxLevel < 1 {
		maxLevel = defaultMaxLevel
	}
	return &SkipList{
		head:     &node{forward: make([]*node, maxLevel)},
		maxLevel: maxLevel,
		level:    1,
		rng:      rng,
	}
}

// Put inserts or updates key with a defensive copy of value.
func (s *SkipList) Put(key, value []byte) {
	s.upsert(key, value, false)
}

// Delete inserts or updates key as a tombstone entry.
func (s *SkipList) Delete(key []byte) {
	s.upsert(key, nil, true)
}

func (s *SkipList) upsert(key, value []byte, deleted bool) {
	update := make([]*node, s.maxLevel)
	curr := s.head

	for lvl := s.level - 1; lvl >= 0; lvl-- {
		for next := curr.forward[lvl]; next != nil && bytes.Compare(next.key, key) < 0; next = curr.forward[lvl] {
			curr = next
		}
		update[lvl] = curr
	}

	target := curr.forward[0]
	if target != nil && bytes.Equal(target.key, key) {
		oldValLen := int64(len(target.value))
		if deleted {
			target.value = nil
			target.deleted = true
			s.size -= oldValLen
		} else {
			clonedVal := cloneBytes(value)
			target.value = clonedVal
			target.deleted = false
			s.size += int64(len(clonedVal)) - oldValLen
		}
		return
	}

	nodeLevel := s.randomLevel()
	if nodeLevel > s.level {
		for lvl := s.level; lvl < nodeLevel; lvl++ {
			update[lvl] = s.head
		}
		s.level = nodeLevel
	}

	clonedKey := cloneBytes(key)
	var clonedVal []byte
	if !deleted {
		clonedVal = cloneBytes(value)
	}

	n := &node{
		key:     clonedKey,
		value:   clonedVal,
		deleted: deleted,
		forward: make([]*node, nodeLevel),
	}

	for lvl := 0; lvl < nodeLevel; lvl++ {
		n.forward[lvl] = update[lvl].forward[lvl]
		update[lvl].forward[lvl] = n
	}

	s.count++
	s.size += int64(len(clonedKey)+len(clonedVal)) + baseNodeOverhead + int64(nodeLevel*pointerSizeBytes)
}

// Get looks up key in the Skip List.
// Returns (clonedValue, deleted, found). If deleted is true, the caller must treat the key as absent
// and stop searching older LSM layers.
func (s *SkipList) Get(key []byte) ([]byte, bool, bool) {
	curr := s.head
	for lvl := s.level - 1; lvl >= 0; lvl-- {
		for next := curr.forward[lvl]; next != nil && bytes.Compare(next.key, key) < 0; next = curr.forward[lvl] {
			curr = next
		}
	}

	target := curr.forward[0]
	if target == nil || !bytes.Equal(target.key, key) {
		return nil, false, false
	}

	if target.deleted {
		return nil, true, true
	}
	return cloneBytes(target.value), false, true
}

// ApproximateSize returns the estimated byte footprint of the Skip List in memory.
func (s *SkipList) ApproximateSize() int64 {
	return s.size
}

// Len returns the number of distinct keys stored (including tombstones).
func (s *SkipList) Len() int {
	return s.count
}

// Iterator returns an ordered iterator over all entries in ascending lexicographical key order.
func (s *SkipList) Iterator() Iterator {
	return &skipListIterator{list: s}
}

func (s *SkipList) randomLevel() int {
	lvl := 1
	for lvl < s.maxLevel && s.rng.IntN(levelBranching) == 0 {
		lvl++
	}
	return lvl
}

func cloneBytes(b []byte) []byte {
	if b == nil {
		return nil
	}
	out := make([]byte, len(b))
	copy(out, b)
	return out
}

type skipListIterator struct {
	list    *SkipList
	curr    *node
	started bool
}

func (it *skipListIterator) Next() bool {
	if !it.started {
		it.started = true
		it.curr = it.list.head.forward[0]
		return it.curr != nil
	}
	if it.curr == nil {
		return false
	}
	it.curr = it.curr.forward[0]
	return it.curr != nil
}

func (it *skipListIterator) Seek(target []byte) bool {
	it.started = true
	curr := it.list.head
	for lvl := it.list.level - 1; lvl >= 0; lvl-- {
		for next := curr.forward[lvl]; next != nil && bytes.Compare(next.key, target) < 0; next = curr.forward[lvl] {
			curr = next
		}
	}
	it.curr = curr.forward[0]
	return it.curr != nil
}

func (it *skipListIterator) Entry() Entry {
	if it.curr == nil {
		return Entry{}
	}
	return Entry{
		Key:     cloneBytes(it.curr.key),
		Value:   cloneBytes(it.curr.value),
		Deleted: it.curr.deleted,
	}
}
