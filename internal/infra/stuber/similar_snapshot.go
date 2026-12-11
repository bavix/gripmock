package stuber

import (
	"math/bits"
	"slices"
	"sync"

	"github.com/zeebo/xxh3"
)

type similarGroup struct {
	rep    *Stub
	fields int
	simple bool
	stubs  []*Stub
}

type similarSnapshot struct {
	groups []*similarGroup
}

type similarCache struct {
	mu        sync.RWMutex
	version   uint64
	snapshots map[uint64]*similarSnapshot
}

func (c *similarCache) load(position uint64) *similarSnapshot {
	c.mu.RLock()
	snapshot := c.snapshots[position]
	c.mu.RUnlock()

	return snapshot
}

func (c *similarCache) currentVersion() uint64 {
	c.mu.RLock()
	version := c.version
	c.mu.RUnlock()

	return version
}

func (c *similarCache) storeIfUnchanged(position uint64, version uint64, snapshot *similarSnapshot) {
	c.mu.Lock()
	if c.version == version {
		c.snapshots[position] = snapshot
	}
	c.mu.Unlock()
}

func (c *similarCache) invalidate(position uint64) {
	c.mu.Lock()
	c.version++
	delete(c.snapshots, position)
	c.mu.Unlock()
}

func (c *similarCache) reset() {
	c.mu.Lock()
	c.version++
	clear(c.snapshots)
	c.mu.Unlock()
}

const (
	similarSignatureMix         = uint64(0x9e3779b97f4a7c15)
	similarSignatureRotate      = uint64(63)
	similarSignatureMult        = uint64(0x517cc1b727220a95)
	similarSignatureFields      = uint64(0x2d358dccaa6c78a5)
	similarSignatureStream      = uint64(0x01)
	similarSignatureCount       = uint64(0x02)
	similarSignatureSize        = uint64(0x03)
	similarSignatureSimple      = uint64(0x04)
	similarSignatureEquals      = uint64(0x11)
	similarSignatureContains    = uint64(0x12)
	similarSignatureMatches     = uint64(0x13)
	similarSignatureGlob        = uint64(0x14)
	similarSignatureAnyOf       = uint64(0x15)
	similarSignatureAltEquals   = uint64(0x21)
	similarSignatureAltContains = uint64(0x22)
	similarSignatureAltMatches  = uint64(0x23)
	similarSignatureAltGlob     = uint64(0x24)
	similarSignatureStep        = uint64(0x517cc1b727220a95)
	similarSignatureGolden      = uint64(0x9e3779b97f4a7c15)
	similarHashShiftA           = 30
	similarHashShiftB           = 27
	similarHashShiftC           = 31
)

type similarSignature struct {
	sum uint64
	xor uint64
}

func (h *similarSignature) add(value, tag uint64) {
	token := value ^ tag*similarSignatureMix
	token ^= token >> similarHashShiftA
	token *= 0xbf58476d1ce4e5b9
	token ^= token >> similarHashShiftB
	token *= 0x94d049bb133111eb
	token ^= token >> similarHashShiftC

	h.sum += token * similarSignatureMix
	h.xor ^= bits.RotateLeft64(token, int(token&similarSignatureRotate))
}

func (h *similarSignature) addFields(fields map[string]any, tag uint64) {
	h.add(uint64(len(fields)), tag^similarSignatureFields)

	for key := range fields {
		h.add(xxHashSimilarKey(key), tag)
	}
}

func similarSignatureHash(stub *Stub) uint64 {
	var signature similarSignature

	stream := stub.DeclaresStreamMatchers()
	if stream {
		signature.add(1, similarSignatureStream)
	} else {
		signature.add(0, similarSignatureStream)
	}

	count := similarMatcherCount(stub)
	signature.add(uint64(count), similarSignatureCount) //nolint:gosec // Matcher count is non-negative.

	for i := range count {
		input := similarMatcherAt(stub, i)
		base := uint64(i+1) * similarSignatureGolden
		signature.addFields(input.Equals, base^similarSignatureEquals)
		signature.addFields(input.Contains, base^similarSignatureContains)
		signature.addFields(input.Matches, base^similarSignatureMatches)
		signature.addFields(input.Glob, base^similarSignatureGlob)
		signature.add(uint64(len(input.AnyOf)), base^similarSignatureAnyOf)

		for j, alt := range input.AnyOf {
			tag := base ^ uint64(j+1)*similarSignatureStep
			signature.addFields(alt.Equals, tag^similarSignatureAltEquals)
			signature.addFields(alt.Contains, tag^similarSignatureAltContains)
			signature.addFields(alt.Matches, tag^similarSignatureAltMatches)
			signature.addFields(alt.Glob, tag^similarSignatureAltGlob)
		}
	}

	signature.add(uint64(countStubFields(stub)), similarSignatureSize) //nolint:gosec // Field count is non-negative.

	if isQueryIndependentScore(stub) {
		signature.add(1, similarSignatureSimple)
	} else {
		signature.add(0, similarSignatureSimple)
	}

	return signature.sum ^ signature.xor ^ uint64(count)*similarSignatureMult //nolint:gosec
}

func xxHashSimilarKey(key string) uint64 {
	return xxh3.HashString(key)
}

func sameSimilarSignature(a, b *Stub) bool {
	if a.DeclaresStreamMatchers() != b.DeclaresStreamMatchers() ||
		similarMatcherCount(a) != similarMatcherCount(b) ||
		a.Headers.Len() != b.Headers.Len() ||
		isQueryIndependentScore(a) != isQueryIndependentScore(b) {
		return false
	}

	for i := range similarMatcherCount(a) {
		if !sameInputSignature(similarMatcherAt(a, i), similarMatcherAt(b, i)) {
			return false
		}
	}

	return true
}

func sameInputSignature(a, b InputData) bool {
	if !sameFieldKeys(a.Equals, b.Equals) || !sameFieldKeys(a.Contains, b.Contains) ||
		!sameFieldKeys(a.Matches, b.Matches) || !sameFieldKeys(a.Glob, b.Glob) || len(a.AnyOf) != len(b.AnyOf) {
		return false
	}

	for i, alt := range a.AnyOf {
		other := b.AnyOf[i]
		if !sameAnyOfSignature(alt, other) {
			return false
		}
	}

	return true
}

func sameAnyOfSignature(a, b AnyOfElement) bool {
	return sameFieldKeys(a.Equals, b.Equals) && sameFieldKeys(a.Contains, b.Contains) &&
		sameFieldKeys(a.Matches, b.Matches) && sameFieldKeys(a.Glob, b.Glob)
}

func sameFieldKeys(a, b map[string]any) bool {
	if len(a) != len(b) {
		return false
	}

	for key := range a {
		if _, exists := b[key]; !exists {
			return false
		}
	}

	return true
}

func similarMatcherCount(stub *Stub) int {
	if stub.DeclaresStreamMatchers() {
		return len(stub.Inputs)
	}

	return 1
}

func similarMatcherAt(stub *Stub, index int) InputData {
	if stub.DeclaresStreamMatchers() {
		return stub.Inputs[index]
	}

	return stub.Input
}

func isQueryIndependentScore(stub *Stub) bool {
	if stub.DeclaresStreamMatchers() || stub.Headers.Len() != 0 {
		return false
	}

	input := stub.Input

	return len(input.Equals) > 0 && len(input.Contains) == 0 && len(input.Matches) == 0 &&
		len(input.Glob) == 0 && len(input.AnyOf) == 0
}

func buildSimilarSnapshot(bucket []*Stub) *similarSnapshot {
	snapshot := &similarSnapshot{}
	byHash := make(map[uint64][]*similarGroup)

	for _, stub := range bucket {
		hash := similarSignatureHash(stub)

		var group *similarGroup

		for _, candidate := range byHash[hash] {
			if sameSimilarSignature(candidate.rep, stub) {
				group = candidate

				break
			}
		}

		if group == nil {
			group = &similarGroup{
				rep:    stub,
				fields: countStubFields(stub),
				simple: isQueryIndependentScore(stub),
			}
			byHash[hash] = append(byHash[hash], group)
			snapshot.groups = append(snapshot.groups, group)
		}

		group.stubs = append(group.stubs, stub)
	}

	return snapshot
}

func (s *storage) globalSimilarSnapshot(position uint64) *similarSnapshot {
	if snapshot := s.similar.load(position); snapshot != nil {
		return snapshot
	}

	s.mu.RLock()
	version := s.similar.currentVersion()
	bucket := slices.Clone(s.itemSorted[position][""])
	s.mu.RUnlock()

	snapshot := buildSimilarSnapshot(bucket)
	s.similar.storeIfUnchanged(position, version, snapshot)

	return snapshot
}

func (s *storage) sessionStubs(positions []uint64, session string) []*Stub {
	if session == "" {
		return nil
	}

	s.mu.RLock()

	var stubs []*Stub

	for _, position := range positions {
		stubs = append(stubs, s.itemSorted[position][session]...)
	}

	snapshot := slices.Clone(stubs)

	s.mu.RUnlock()

	return snapshot
}
