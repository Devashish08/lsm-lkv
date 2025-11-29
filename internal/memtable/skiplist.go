package memtable

import (
	"bytes"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"
)

const defaultMaxLevel = 12

type node struct {
	key     []byte
	val     atomic.Value
	deleted atomic.Bool
	next    []atomic.Pointer[node]
	height  int
}

type SkipList struct {
	head     *node
	maxLevel int
	mu       sync.Mutex
	rng      *rand.Rand
}

func NewSkipList(maxLevel int) *SkipList {
	if maxLevel <= 0 {
		maxLevel = defaultMaxLevel
	}

	h := &node{
		key:    nil,
		next:   make([]atomic.Pointer[node], maxLevel),
		height: maxLevel,
	}

	return &SkipList{
		head:     h,
		maxLevel: maxLevel,
		rng:      rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), uint64(time.Now().UnixNano()))),
	}
}

func compare(a, b []byte) int {
	return bytes.Compare(a, b)
}

func (s *SkipList) randomHeight() int {
	h := 1

	for h < s.maxLevel && (s.rng.Uint32()&1) == 0 {
		h++
	}

	return h
}

func (s *SkipList) findGreaterOrEqual(target []byte, preds, succs []*node) *node {
	x := s.head
	level := s.maxLevel - 1

	for {
		next := x.next[level].Load()
		if next != nil && compare(next.key, target) < 0 {
			x = next
		} else {
			if preds != nil {
				preds[level] = x
				if succs != nil {
					succs[level] = next
				}
			}

			if level == 0 {
				return next
			}

			level--
		}
	}
}

func (s *SkipList) Get(key []byte) ([]byte, bool) {
	n := s.findGreaterOrEqual(key, nil, nil)

	if n != nil && compare(n.key, key) == 0 {
		if n.deleted.Load() {
			return nil, false
		}

		v := n.val.Load()

		if v == nil {
			return nil, false
		}

		src := v.([]byte)

		out := make([]byte, len(src))
		copy(out, src)

		return out, true
	}

	return nil, false
}

func (s *SkipList) Put(key, value []byte) (inserted bool, prevValLen int) {
	if len(key) == 0 {
		return false, 0
	}

	kcopy := make([]byte, len(key))
	copy(kcopy, key)

	vcopy := make([]byte, len(value))
	copy(vcopy, value)

	preds := make([]*node, s.maxLevel)
	succs := make([]*node, s.maxLevel)

	s.mu.Lock()
	defer s.mu.Unlock()

	existing := s.findGreaterOrEqual(kcopy, preds, succs)
	if existing != nil && compare(existing.key, kcopy) == 0 {
		ov := existing.val.Load()
		if ov != nil {
			prevValLen = len(ov.([]byte))
		}
		existing.val.Store(vcopy)
		existing.deleted.Store(false)
		return true, prevValLen
	}

	h := s.randomHeight()
	n := &node{
		key:    kcopy,
		next:   make([]atomic.Pointer[node], h),
		height: h,
	}

	n.val.Store(vcopy)

	for level := 0; level < h; level++ {
		var succ *node
		if level < len(succs) {
			succ = succs[level]
		}

		n.next[level].Store(succ)
		preds[level].next[level].Store(n)
	}

	return true, 0

}
