package stuber

import (
	"runtime"
	"slices"
)

// searchOptimized performs ultra-fast search with minimal allocations.
func (s *searcher) searchOptimized(query Query) (*Result, error) {
	// Internal stubs (the gripmock health status) live in a separate index and
	// are matched ONLY by the gRPC health service, which sets the flag. They are
	// invisible to every user-facing surface (list/get/search/inspect/verify/MCP).
	if query.allowsInternalStubs() {
		if result := s.matchInternalStubs(query); result != nil {
			return result, nil
		}
	}

	// Fast path: ask the equals index for the handful of stubs that could
	// match, instead of walking every stub registered for this service and
	// method. It only ever narrows the set, so a hit here is the same answer
	// the full scan would have produced; anything else falls through below.
	if result := s.searchIndexed(query); result != nil {
		return result, nil
	}

	candidates, err := s.resolveSearchCandidates(query)
	if err != nil {
		return nil, err
	}

	// candidates comes from the pool and is only read during processStubs --
	// the Result keeps *Stub pointers, never the slice itself.
	defer releaseStubs(candidates)

	return s.processStubs(query, candidates)
}

func (s *searcher) searchIndexed(query Query) *Result {
	visible, ok := s.visibleIndexedCandidates(query)
	if !ok {
		return nil
	}

	if len(visible) > 0 {
		result, err := s.processStubs(query, visible)
		if err == nil && result != nil && result.Found() != nil {
			return result
		}
	}

	similar := s.bestSimilarStub(query)
	if similar == nil {
		return nil
	}

	return &Result{similar: similar}
}

func (s *searcher) bestSimilarStub(query Query) *Stub {
	positions, err := s.storage.posByPN(query.Service, query.Method)
	if err != nil {
		return nil
	}

	eligible := func(stub *Stub) bool {
		return s.isVisibleAndNotExhausted(stub, query.Session)
	}

	var best similarCandidate

	for _, position := range positions {
		candidate := s.bestGlobalSimilar(query, s.storage.globalSimilarSnapshot(position), eligible)
		if candidate.stub != nil && betterSimilar(best, candidate) {
			best = candidate
		}
	}

	if query.Session != "" {
		stubs := s.storage.sessionStubs(positions, query.Session)

		var visible []*Stub

		for _, stub := range stubs {
			if eligible(stub) {
				visible = append(visible, stub)
			}
		}

		candidate := s.bestSimilarCandidate(query, visible)
		if candidate.stub != nil && betterSimilar(best, candidate) {
			best = candidate
		}
	}

	return best.stub
}

func (s *searcher) bestGlobalSimilar(
	query Query,
	snapshot *similarSnapshot,
	eligible func(*Stub) bool,
) similarCandidate {
	entries := s.similarTierEntries(query, snapshot)

	for start := 0; start < len(entries); {
		end := start + 1
		for end < len(entries) && sameSimilarTier(entries[start], entries[end]) {
			end++
		}

		if best := s.bestSimilarTier(query, entries[start:end], eligible); best.stub != nil {
			return best
		}

		start = end
	}

	return similarCandidate{}
}

type similarTierEntry struct {
	group       *similarGroup
	specificity int
}

func (s *searcher) similarTierEntries(query Query, snapshot *similarSnapshot) []similarTierEntry {
	entries := make([]similarTierEntry, len(snapshot.groups))
	for i, group := range snapshot.groups {
		entries[i] = similarTierEntry{group: group, specificity: s.calcSpecificity(group.rep, query)}
	}

	slices.SortFunc(entries, compareSimilarTierEntries)

	return entries
}

func compareSimilarTierEntries(a, b similarTierEntry) int {
	if a.specificity > b.specificity {
		return -1
	}

	if a.specificity < b.specificity {
		return 1
	}

	if a.group.fields < b.group.fields {
		return -1
	}

	if a.group.fields > b.group.fields {
		return 1
	}

	return 0
}

func sameSimilarTier(a, b similarTierEntry) bool {
	return a.specificity == b.specificity && a.group.fields == b.group.fields
}

func (s *searcher) bestSimilarTier(
	query Query,
	entries []similarTierEntry,
	eligible func(*Stub) bool,
) similarCandidate {
	var best similarCandidate

	for _, current := range entries {
		candidate := s.groupWinner(query, current.group, current.specificity, eligible)
		if candidate.stub != nil && betterSimilar(best, candidate) {
			best = candidate
		}
	}

	return best
}

func (s *searcher) groupWinner(
	query Query,
	group *similarGroup,
	specificity int,
	eligible func(*Stub) bool,
) similarCandidate {
	if group.simple {
		// shortcut: exhausted leaders are scanned linearly; add a cursor if bulk Times exhaustion profiles hot.
		for _, stub := range group.stubs {
			if eligible(stub) {
				return similarCandidate{
					stub: stub, specificity: specificity, fieldCount: group.fields,
					score: float64(stub.Priority) * PriorityMultiplier,
				}
			}
		}

		return similarCandidate{}
	}

	var best similarCandidate

	for _, stub := range group.stubs {
		if !eligible(stub) {
			continue
		}

		candidate := similarCandidate{
			stub: stub, specificity: specificity, fieldCount: group.fields,
			score: s.scoreWithPriority(query, stub),
		}
		if betterSimilar(best, candidate) {
			best = candidate
		}
	}

	return best
}

func (s *searcher) visibleIndexedCandidates(query Query) ([]*Stub, bool) {
	if len(query.Input) != 1 {
		return nil, false
	}

	indexes, err := s.storage.posByPN(query.Service, query.Method)
	if err != nil {
		return nil, false
	}

	candidates, ok := s.storage.indexedCandidates(indexes, query.Input[0])
	if !ok {
		return nil, false
	}

	visible := candidates[:0]

	for _, stub := range candidates {
		if s.isVisibleAndNotExhausted(stub, query.Session) {
			visible = append(visible, stub)
		}
	}

	return visible, true
}

// matchInternalStubs searches ONLY the reserved internal storage. It returns a
// result when an internal stub matches, or nil to fall through to user stubs.
func (s *searcher) matchInternalStubs(query Query) *Result {
	if s.internalStorage == nil {
		return nil
	}

	seq, err := s.internalStorage.FindAllAvailable(query.Service, query.Method, query.Session)
	if err != nil {
		return nil
	}

	candidates := collectStubs(seq)
	if len(candidates) == 0 {
		return nil
	}

	result, err := s.processStubs(query, candidates)
	if err != nil || result == nil || result.Found() == nil {
		return nil
	}

	return result
}

func (s *searcher) resolveSearchCandidates(query Query) ([]*Stub, error) {
	lookup := s.lookup(query.Session)

	stubs, err := lookup.LookupServiceAvailable(query.Service, query.Method)
	if err == nil {
		return collectStubsPooled(stubs), nil
	}

	if query.StrictService {
		return nil, ErrStubNotFound
	}

	if !lookup.HasMethodAvailable(query.Method) {
		return nil, ErrStubNotFound
	}

	candidates := collectStubsPooled(lookup.LookupMethodAvailable(query.Method))
	if len(candidates) == 0 {
		releaseStubs(candidates)

		return nil, ErrStubNotFound
	}

	return candidates, nil
}

// processStubs processes the collected stubs with ultra-fast paths.
func (s *searcher) processStubs(query Query, stubs []*Stub) (*Result, error) {
	if len(stubs) == 0 {
		return nil, ErrStubNotFound
	}

	if len(stubs) == 1 {
		return s.processSingleStub(query, stubs[0])
	}

	// Parallel processing for multiple stubs
	if len(stubs) >= parallelProcessingThreshold {
		return s.processStubsParallel(query, stubs)
	}

	// Single-threaded processing for small sets
	return s.processStubsSequential(query, stubs)
}

// processStubsSequential processes stubs sequentially (original logic).
func (s *searcher) processStubsSequential(query Query, stubs []*Stub) (*Result, error) {
	matches := s.collectSequentialCandidates(query, stubs)
	sortRankedMatches(matches)

	// The similar stub is only reported when no match can be reserved, so its
	// (expensive) full-scan search runs lazily.
	return s.resultFromRankedMatches(query, matches, func() *Stub {
		return s.bestSimilarCandidate(query, stubs).stub
	})
}

func (s *searcher) processSingleStub(query Query, stub *Stub) (*Result, error) {
	if s.fastMatchV2(query, stub) {
		if matchNumber, ok := s.tryReserve(query, stub); ok {
			return &Result{found: stub, matchNumber: matchNumber}, nil
		}
	}

	return &Result{similar: stub}, nil
}

// collectSequentialCandidates ranks the stubs matching the query.
//
// Ranking a stub (specificity + score + field count) is far more expensive than
// testing whether it matches at all, and the ranking of a non-matching stub is
// only ever read to choose the `similar` stub reported when nothing matched.
// So the cheap boolean test runs over every candidate here, and ranking runs
// only over the (normally tiny) matched subset; the similar-stub pass is
// deferred to bestSimilarCandidate and skipped entirely on the happy path.
// With a large stub set under one service/method this avoids scoring hundreds
// of thousands of stubs on every successful request.
func (s *searcher) collectSequentialCandidates(query Query, stubs []*Stub) []rankedMatch {
	var matches []rankedMatch

	for _, stub := range stubs {
		if s.fastMatchV2(query, stub) {
			matches = append(matches, s.rankedMatchFor(query, stub))
		}
	}

	return matches
}

func (s *searcher) bestSimilarCandidate(query Query, stubs []*Stub) similarCandidate {
	if hasExpensiveSimilarScore(stubs) {
		return s.bestSimilarPrunedCandidate(query, stubs)
	}

	var best similarCandidate

	for _, stub := range stubs {
		candidate := s.buildSimilarCandidateFromRanked(stub, s.rankedMatchFor(query, stub))
		if betterSimilar(best, candidate) {
			best = candidate
		}
	}

	return best
}

func (s *searcher) bestSimilarPrunedCandidate(query Query, stubs []*Stub) similarCandidate {
	best, contenders := s.bestSimilarStructure(query, stubs)
	if best.stub == nil {
		return best
	}

	best.score = s.scoreWithPriority(query, best.stub)
	if contenders == 1 {
		return best
	}

	for _, stub := range stubs {
		if stub == best.stub {
			continue
		}

		if contenders != len(stubs) && (s.calcSpecificity(stub, query) != best.specificity || countStubFields(stub) != best.fieldCount) {
			continue
		}

		candidate := similarCandidate{
			stub: stub, specificity: best.specificity, fieldCount: best.fieldCount,
			score: s.scoreWithPriority(query, stub),
		}

		if betterSimilar(best, candidate) {
			best = candidate
		}
	}

	return best
}

func hasExpensiveSimilarScore(stubs []*Stub) bool {
	for _, stub := range stubs {
		if stub.DeclaresStreamMatchers() || stub.Headers.Len() > 0 ||
			len(stub.Input.Contains) > 0 || len(stub.Input.Matches) > 0 ||
			len(stub.Input.Glob) > 0 || len(stub.Input.AnyOf) > 0 {
			return true
		}
	}

	return false
}

func (s *searcher) bestSimilarStructure(query Query, stubs []*Stub) (similarCandidate, int) {
	var best similarCandidate

	contenders := 0

	for _, stub := range stubs {
		specificity := s.calcSpecificity(stub, query)
		if best.stub != nil && specificity < best.specificity {
			continue
		}

		fieldCount := countStubFields(stub)
		if best.stub != nil && specificity == best.specificity && fieldCount > best.fieldCount {
			continue
		}

		if best.stub == nil || specificity != best.specificity || fieldCount != best.fieldCount {
			best = similarCandidate{stub: stub, specificity: specificity, fieldCount: fieldCount}
			contenders = 0
		}

		contenders++
	}

	return best, contenders
}

func (s *searcher) reserveFirstRankedMatch(query Query, matches []rankedMatch) (*Stub, int) {
	for _, match := range matches {
		if matchNumber, ok := s.tryReserve(query, match.stub); ok {
			return match.stub, matchNumber
		}
	}

	return nil, 0
}

// resultFromRankedMatches reserves the best ranked match, falling back to the
// closest similar stub. similarFn is only invoked on that fallback path, so
// callers can skip computing it while a match looks reservable.
func (s *searcher) resultFromRankedMatches(query Query, matches []rankedMatch, similarFn func() *Stub) (*Result, error) {
	if found, matchNumber := s.reserveFirstRankedMatch(query, matches); found != nil {
		return &Result{found: found, matchNumber: matchNumber}, nil
	}

	if similar := similarFn(); similar != nil {
		return &Result{similar: similar}, nil
	}

	return nil, ErrStubNotFound
}

// processStubsParallel processes stubs in parallel using goroutines. The
// worker count is capped at GOMAXPROCS: a fixed small chunk size (e.g. 50)
// spawns one goroutine per chunk regardless of total candidate count, which
// at large stub counts (hundreds of thousands) fans out into thousands of
// goroutines per request -- goroutine/channel overhead then dominates over
// the actual matching work, especially under concurrent requests competing
// for the same limited CPUs.
func (s *searcher) processStubsParallel(query Query, stubs []*Stub) (*Result, error) {
	chunkSize := parallelChunkSize(len(stubs))

	numChunks := (len(stubs) + chunkSize - 1) / chunkSize
	results := make(chan []rankedMatch, numChunks)

	for i := range numChunks {
		start := i * chunkSize

		end := min(start+chunkSize, len(stubs))
		go func(chunkStubs []*Stub) {
			results <- s.collectSequentialCandidates(query, chunkStubs)
		}(stubs[start:end])
	}

	bestMatches := collectChunkResults(results, numChunks)
	sortRankedMatches(bestMatches)

	// Same lazy similar-stub search as the sequential path.
	return s.resultFromRankedMatches(query, bestMatches, func() *Stub {
		return s.bestSimilarCandidate(query, stubs).stub
	})
}

// parallelChunkSize returns a chunk size that caps the number of goroutines
// spawned by processStubsParallel at GOMAXPROCS, so goroutine count scales
// with available CPUs instead of candidate count.
func parallelChunkSize(numStubs int) int {
	workers := max(runtime.GOMAXPROCS(0), 1)
	chunkSize := (numStubs + workers - 1) / workers

	return max(chunkSize, 1)
}

func collectChunkResults(results chan []rankedMatch, numChunks int) []rankedMatch {
	// Matches are normally a tiny fraction of the candidates, so start empty
	// and let append size it; pre-allocating per chunk would over-allocate.
	bestMatches := make([]rankedMatch, 0, numChunks)

	for range numChunks {
		bestMatches = append(bestMatches, <-results...)
	}

	return bestMatches
}
