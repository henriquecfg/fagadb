package memtable

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"testing"
)

func TestSkipListPutGetDelete(t *testing.T) {
	sl := newSkipListWithRand(defaultMaxLevel, rand.New(rand.NewPCG(1, 2)))

	// Absent key.
	if val, deleted, found := sl.Get([]byte("missing")); found || deleted || val != nil {
		t.Fatalf("expected missing key to return (nil, false, false), got (%q, %t, %t)", val, deleted, found)
	}

	// Insert key.
	sl.Put([]byte("user:1"), []byte("Henrique"))
	val, deleted, found := sl.Get([]byte("user:1"))
	if !found || deleted || !bytes.Equal(val, []byte("Henrique")) {
		t.Fatalf("expected (Henrique, false, true), got (%q, %t, %t)", val, deleted, found)
	}
	if sl.Len() != 1 {
		t.Fatalf("expected Len() == 1, got %d", sl.Len())
	}

	// Overwrite existing key.
	sizeBefore := sl.ApproximateSize()
	sl.Put([]byte("user:1"), []byte("Henrique Silva"))
	val, deleted, found = sl.Get([]byte("user:1"))
	if !found || deleted || !bytes.Equal(val, []byte("Henrique Silva")) {
		t.Fatalf("expected overwritten value, got (%q, %t, %t)", val, deleted, found)
	}
	if sl.Len() != 1 {
		t.Fatalf("expected Len() to remain 1 after overwrite, got %d", sl.Len())
	}
	if sl.ApproximateSize() != sizeBefore+int64(len(" Silva")) {
		t.Fatalf("expected ApproximateSize delta +%d, got before=%d after=%d", len(" Silva"), sizeBefore, sl.ApproximateSize())
	}

	// Delete existing key writes a tombstone.
	sl.Delete([]byte("user:1"))
	val, deleted, found = sl.Get([]byte("user:1"))
	if !found || !deleted || val != nil {
		t.Fatalf("expected tombstone (nil, true, true), got (%q, %t, %t)", val, deleted, found)
	}
	if sl.Len() != 1 {
		t.Fatalf("expected Len() == 1 for tombstone entry, got %d", sl.Len())
	}

	// Delete non-existent key also stores a tombstone (needed to shadow older SSTables).
	sl.Delete([]byte("ghost"))
	val, deleted, found = sl.Get([]byte("ghost"))
	if !found || !deleted || val != nil {
		t.Fatalf("expected tombstone for absent key, got (%q, %t, %t)", val, deleted, found)
	}
	if sl.Len() != 2 {
		t.Fatalf("expected Len() == 2, got %d", sl.Len())
	}

	// Re-insert deleted key clears tombstone.
	sl.Put([]byte("user:1"), []byte("Back"))
	val, deleted, found = sl.Get([]byte("user:1"))
	if !found || deleted || !bytes.Equal(val, []byte("Back")) {
		t.Fatalf("expected re-inserted value, got (%q, %t, %t)", val, deleted, found)
	}
}

func TestSkipListEmptyValueAndDefensiveCopy(t *testing.T) {
	sl := NewSkipList()

	key := []byte("empty")
	val := []byte("")
	sl.Put(key, val)

	// Mutate caller's key buffer after Put.
	key[0] = 'X'

	got, deleted, found := sl.Get([]byte("empty"))
	if !found || deleted {
		t.Fatalf("expected empty value to be found and not deleted, got deleted=%t found=%t", deleted, found)
	}
	if len(got) != 0 || got == nil {
		t.Fatalf("expected non-nil empty slice, got %#v", got)
	}

	// Mutating returned slice must not corrupt stored value.
	sl.Put([]byte("k"), []byte("abc"))
	got, _, _ = sl.Get([]byte("k"))
	got[0] = 'Z'

	gotAgain, _, _ := sl.Get([]byte("k"))
	if !bytes.Equal(gotAgain, []byte("abc")) {
		t.Fatalf("stored value was mutated through returned slice: got %q", gotAgain)
	}
}

func TestSkipListIteratorOrderAndSeek(t *testing.T) {
	sl := newSkipListWithRand(defaultMaxLevel, rand.New(rand.NewPCG(42, 99)))

	const n = 200
	// Insert keys in shuffled order.
	perm := rand.New(rand.NewPCG(7, 8)).Perm(n)
	for _, i := range perm {
		k := []byte(fmt.Sprintf("key:%04d", i))
		if i%5 == 0 {
			sl.Delete(k)
		} else {
			sl.Put(k, []byte(fmt.Sprintf("val:%04d", i)))
		}
	}

	// Full iteration must be strictly ascending.
	it := sl.Iterator()
	idx := 0
	for it.Next() {
		e := it.Entry()
		wantKey := fmt.Sprintf("key:%04d", idx)
		if string(e.Key) != wantKey {
			t.Fatalf("at index %d: want key %q, got %q", idx, wantKey, e.Key)
		}
		if idx%5 == 0 {
			if !e.Deleted {
				t.Fatalf("at index %d: expected tombstone", idx)
			}
		} else {
			wantVal := fmt.Sprintf("val:%04d", idx)
			if e.Deleted || string(e.Value) != wantVal {
				t.Fatalf("at index %d: want value %q, got (%q, deleted=%t)", idx, wantVal, e.Value, e.Deleted)
			}
		}
		idx++
	}
	if idx != n {
		t.Fatalf("expected %d entries from iterator, got %d", n, idx)
	}

	// Seek to exact key.
	it2 := sl.Iterator()
	if !it2.Seek([]byte("key:0100")) {
		t.Fatalf("expected Seek(key:0100) to succeed")
	}
	if string(it2.Entry().Key) != "key:0100" {
		t.Fatalf("expected key:0100, got %q", it2.Entry().Key)
	}
	if !it2.Next() || string(it2.Entry().Key) != "key:0101" {
		t.Fatalf("expected Next() after Seek to yield key:0101, got %q", it2.Entry().Key)
	}

	// Seek between keys lands on the next greater key.
	if !it2.Seek([]byte("key:0050a")) {
		t.Fatalf("expected Seek(key:0050a) to land on key:0051")
	}
	if string(it2.Entry().Key) != "key:0051" {
		t.Fatalf("expected key:0051, got %q", it2.Entry().Key)
	}

	// Seek past max key returns false.
	if it2.Seek([]byte("zzz")) {
		t.Fatalf("expected Seek past end to return false")
	}
	if it2.Next() {
		t.Fatalf("expected Next() after exhausted Seek to return false")
	}
}
