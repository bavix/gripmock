package stuber

import (
	"maps"
	"slices"

	"github.com/google/uuid"
)

// upsert inserts or updates the given Stubs in storage.
// Optimized for minimal allocations and maximum performance.
func (s *storage) upsert(values ...*Stub) []uuid.UUID {
	if len(values) == 0 {
		return nil
	}

	// Pre-allocate with exact size to minimize allocations
	results := make([]uuid.UUID, len(values))

	s.mu.Lock()
	defer s.mu.Unlock()

	// itemSorted buckets touched by this call are appended to unsorted below
	// and sorted exactly once, after the loop -- see resortTouched.
	touched := make(map[uint64]map[string]struct{}, len(values))

	// Process all values in a single pass (direct field access for performance)
	for i, v := range values {
		results[i] = v.ID

		if old, exists := s.itemsByID[v.ID]; exists {
			s.removeStubIndexes(old)
		}

		leftID := s.id(v.Service)
		rightID := s.id(v.Method)
		index := s.pos(leftID, rightID)

		s.upsertSessionIndex(s.itemSorted, index, v.Session, v)
		s.indexStub(index, v)
		s.upsertMethodSessionIndex(rightID, v.Session, v)
		s.incrementSession(v.Session)
		s.itemsByID[v.ID] = v
		s.lefts[leftID] = struct{}{}

		markTouched(touched, index, v.Session)

		if v.Session == "" {
			s.similar.invalidate(index)
		}
	}

	s.resortTouched(touched)

	return results
}

// markTouched records that (index, session) received an unsorted append and
// needs a sort pass before it's next read.
func markTouched(touched map[uint64]map[string]struct{}, index uint64, session string) {
	sessions, ok := touched[index]
	if !ok {
		sessions = make(map[string]struct{}, 1)
		touched[index] = sessions
	}

	sessions[session] = struct{}{}
}

// resortTouched sorts each (index, session) bucket touched by the current
// upsert call exactly once, instead of on every subsequent read. Must be
// called while still holding s.mu (write lock).
func (s *storage) resortTouched(touched map[uint64]map[string]struct{}) {
	for index, sessions := range touched {
		buckets := s.itemSorted[index]
		if buckets == nil {
			continue
		}

		for session := range sessions {
			slices.SortFunc(buckets[session], compareStubsByPriorityAndID)
		}
	}
}

// del deletes the Stub values with the given UUIDs from the storage.
// It returns the number of Stub values that were successfully deleted.
func (s *storage) del(keys ...uuid.UUID) int {
	s.mu.Lock()
	defer s.mu.Unlock()

	deleted := 0

	for _, key := range keys {
		if v, ok := s.itemsByID[key]; ok {
			s.removeStubIndexes(v)
			delete(s.itemsByID, key)

			deleted++
		}
	}

	return deleted
}

// delBySession deletes all Stub values belonging to the given session.
// It returns the number of Stub values that were deleted.
func (s *storage) delBySession(session string) int {
	if session == "" {
		return 0
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var deleted int

	for position, buckets := range s.itemSorted {
		targets := buckets[session]
		if len(targets) == 0 {
			continue
		}

		for _, stub := range targets {
			delete(s.itemsByID, stub.ID)
		}

		deleted += len(targets)

		delete(buckets, session)

		if len(buckets) == 0 {
			delete(s.itemSorted, position)
		}

		s.removeSessionIndexes(position, s.id(targets[0].Method), session)
	}

	delete(s.sessions, session)

	return deleted
}

func (s *storage) removeSessionIndexes(position uint64, methodID uint32, session string) {
	if buckets := s.methodSorted[methodID]; buckets != nil {
		delete(buckets, session)

		if len(buckets) == 0 {
			delete(s.methodSorted, methodID)
		}
	}

	if stubs := removeStubsBySession(s.unindexed[position], session); len(stubs) == 0 {
		delete(s.unindexed, position)
	} else {
		s.unindexed[position] = stubs
	}

	byShape := s.equalsIndex[position]
	removeSessionShapeIndexes(byShape, session)

	if len(byShape) == 0 {
		delete(s.equalsIndex, position)
	}
}

func removeSessionShapeIndexes(byShape map[uint64][]*equalsIndexShape, session string) {
	for shapeHash, shapes := range byShape {
		for _, shape := range shapes {
			for field, byValue := range shape.byField {
				for value, stubs := range byValue {
					byValue[value] = removeStubsBySession(stubs, session)
					if len(byValue[value]) == 0 {
						delete(byValue, value)
					}
				}

				if len(byValue) == 0 {
					delete(shape.byField, field)
				}
			}
		}

		shapes = slices.DeleteFunc(shapes, func(shape *equalsIndexShape) bool {
			return len(shape.byField) == 0
		})
		if len(shapes) == 0 {
			delete(byShape, shapeHash)
		} else {
			byShape[shapeHash] = shapes
		}
	}
}

func removeStubsBySession(stubs []*Stub, session string) []*Stub {
	kept := stubs[:0]
	for _, stub := range stubs {
		if stub.Session != session {
			kept = append(kept, stub)
		}
	}

	clear(stubs[len(kept):])

	return kept
}

func (s *storage) removeStubIndexes(stub *Stub) {
	pos := s.pos(s.id(stub.Service), s.id(stub.Method))
	if stub.Session == "" {
		s.similar.invalidate(pos)
	}

	s.removeSessionIndex(s.itemSorted, pos, stub.Session, stub.ID)
	s.deindexStub(pos, stub)
	methodID := s.id(stub.Method)
	s.removeMethodSessionIndex(methodID, stub.Session, stub.ID)
	s.decrementSession(stub.Session)
}

func (s *storage) incrementSession(session string) {
	if session == "" {
		return
	}

	s.sessions[session]++
}

func (s *storage) decrementSession(session string) {
	if session == "" {
		return
	}

	next := s.sessions[session] - 1
	if next <= 0 {
		delete(s.sessions, session)

		return
	}

	s.sessions[session] = next
}

func (s *storage) sessionsList() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	sessions := slices.Collect(maps.Keys(s.sessions))
	if sessions == nil {
		return []string{}
	}

	slices.Sort(sessions)

	return sessions
}

func (s *storage) upsertSessionIndex(
	sorted map[uint64]map[string][]*Stub,
	key uint64,
	session string,
	stub *Stub,
) {
	sortedBuckets := sorted[key]
	if sortedBuckets == nil {
		sortedBuckets = make(map[string][]*Stub)
		sorted[key] = sortedBuckets
	}

	sortedBuckets[session] = append(sortedBuckets[session], stub)
}

func (s *storage) upsertMethodSessionIndex(key uint32, session string, stub *Stub) {
	sortedBuckets := s.methodSorted[key]
	if sortedBuckets == nil {
		sortedBuckets = make(map[string][]*Stub)
		s.methodSorted[key] = sortedBuckets
	}

	sortedBuckets[session] = append(sortedBuckets[session], stub)
}

func (s *storage) removeSessionIndex(
	sorted map[uint64]map[string][]*Stub,
	key uint64,
	session string,
	id uuid.UUID,
) {
	sortedBuckets, exists := sorted[key]
	if !exists {
		return
	}

	sortedBuckets[session] = removeSortedStubByID(sortedBuckets[session], id)
	if len(sortedBuckets[session]) == 0 {
		delete(sortedBuckets, session)
	}

	if len(sortedBuckets) == 0 {
		delete(sorted, key)
	}
}

func (s *storage) removeMethodSessionIndex(key uint32, session string, id uuid.UUID) {
	sortedBuckets, exists := s.methodSorted[key]
	if !exists {
		return
	}

	sortedBuckets[session] = removeSortedStubByID(sortedBuckets[session], id)
	if len(sortedBuckets[session]) == 0 {
		delete(sortedBuckets, session)
	}

	if len(sortedBuckets) == 0 {
		delete(s.methodSorted, key)
	}
}
