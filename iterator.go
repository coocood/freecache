package freecache

import (
	"unsafe"
)

// Iterator iterates the entries for the cache.
type Iterator struct {
	cache      *Cache
	segmentIdx int
	slotIdx    int
	entryIdx   int

	// slotStarted reports whether entryIdx has been set for the current slot.
	slotStarted bool
}

// Entry represents a key/value pair.
type Entry struct {
	Key      []byte
	Value    []byte
	ExpireAt uint32
}

// Next returns the next entry for the iterator.
// The order of the entries is not guaranteed.
// If there is no more entries to return, nil will be returned.
//
// It is safe to Del the entry that Next has just returned. Deleting any other
// entry, or calling Set, while iterating can make the iterator skip an entry
// or return one twice.
func (it *Iterator) Next() *Entry {
	for it.segmentIdx < 256 {
		entry := it.nextForSegment(it.segmentIdx)
		if entry != nil {
			return entry
		}
		it.segmentIdx++
		it.slotIdx = 0
		it.slotStarted = false
	}
	return nil
}

func (it *Iterator) nextForSegment(segIdx int) *Entry {
	it.cache.locks[segIdx].Lock()
	defer it.cache.locks[segIdx].Unlock()
	seg := &it.cache.segments[segIdx]
	for it.slotIdx < 256 {
		entry := it.nextForSlot(seg, it.slotIdx)
		if entry != nil {
			return entry
		}
		it.slotIdx++
		it.slotStarted = false
	}
	return nil
}

// nextForSlot walks a slot from its last entry to its first. entryIdx is the
// number of entries of the slot that are still to visit. Cache.Del closes the
// gap of a deleted entry by shifting the entries after it one place down, so
// deleting the entry that was just returned only moves entries that were
// already visited.
func (it *Iterator) nextForSlot(seg *segment, slotId int) *Entry {
	slotOff := int32(it.slotIdx) * seg.slotCap
	slot := seg.slotsData[slotOff : slotOff+seg.slotLens[it.slotIdx] : slotOff+seg.slotCap]
	if !it.slotStarted || it.entryIdx > len(slot) {
		// First visit of this slot, or the slot shrank since the last call.
		it.entryIdx = len(slot)
		it.slotStarted = true
	}
	for it.entryIdx > 0 {
		it.entryIdx--
		ptr := slot[it.entryIdx]
		now := seg.timer.Now()
		var hdrBuf [ENTRY_HDR_SIZE]byte
		seg.rb.ReadAt(hdrBuf[:], ptr.offset)
		hdr := (*entryHdr)(unsafe.Pointer(&hdrBuf[0]))
		if hdr.expireAt == 0 || hdr.expireAt > now {
			entry := new(Entry)
			entry.Key = make([]byte, hdr.keyLen)
			entry.Value = make([]byte, hdr.valLen)
			entry.ExpireAt = hdr.expireAt
			seg.rb.ReadAt(entry.Key, ptr.offset+ENTRY_HDR_SIZE)
			seg.rb.ReadAt(entry.Value, ptr.offset+ENTRY_HDR_SIZE+int64(hdr.keyLen))
			return entry
		}
	}
	return nil
}

// NewIterator creates a new iterator for the cache.
func (cache *Cache) NewIterator() *Iterator {
	return &Iterator{
		cache: cache,
	}
}
