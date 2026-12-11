package stuber

import (
	"math/bits"
	"path"
	"regexp/syntax"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/zeebo/xxh3"

	"github.com/bavix/gripmock/v3/internal/infra/deeply"
)

// The equals index turns the common "one stub per input value" setup from a
// full scan of every stub registered for a service/method into a map lookup.
//
// It is a pure fast path: it only ever narrows the candidate set, never
// changes how candidates are matched or ranked, and the caller falls back to
// the full set whenever the index cannot answer (see searcher.searchOptimized).
//
// Soundness. Every indexed field is necessary for a match, even when other
// fields are nested or non-string; the full matcher still checks every field.

type equalsIndexShape struct {
	keys    []string
	byField map[string]map[string][]*Stub
}

const (
	shapeHashMix            = uint64(0x9e3779b97f4a7c15)
	shapeHashRotateMask     = uint64(63)
	shapeHashLengthMultiply = uint64(0x517cc1b727220a95)
)

func indexShapeFor(stub *Stub) (map[string]any, bool, uint64, bool) {
	fields, pattern, ok := indexableFields(stub)
	if !ok {
		return nil, false, 0, false
	}

	allowPartialEquals := len(stub.Matchers()[0].Equals) > 0 && !pattern
	indexable := false

	for _, value := range fields {
		str, isString := value.(string)
		if !isString {
			if allowPartialEquals {
				continue
			}

			return nil, false, 0, false
		}

		if pattern {
			if _, isLiteral := anchoredLiteral(str); !isLiteral {
				return nil, false, 0, false
			}
		}

		indexable = true
	}

	if !indexable {
		return nil, false, 0, false
	}

	return fields, pattern, indexShapeHash(fields), true
}

func indexShapeHash(fields map[string]any) uint64 {
	var sum, xor, count uint64

	for key, value := range fields {
		if _, isString := value.(string); !isString {
			continue
		}

		hash := xxh3.HashString(key)
		sum += hash * shapeHashMix
		xor ^= bits.RotateLeft64(hash, int(hash&shapeHashRotateMask))
		count++
	}

	return sum ^ xor ^ count*shapeHashLengthMultiply
}

func indexShapeFields(fields map[string]any) []string {
	keys := make([]string, 0, len(fields))
	for key, value := range fields {
		if _, isString := value.(string); isString {
			keys = append(keys, key)
		}
	}

	slices.Sort(keys)

	return keys
}

func findIndexShape(shapes []*equalsIndexShape, fields map[string]any) *equalsIndexShape {
	fieldCount := 0

	for _, value := range fields {
		if _, isString := value.(string); isString {
			fieldCount++
		}
	}

	for _, shape := range shapes {
		if len(shape.keys) != fieldCount {
			continue
		}

		matches := true

		for _, key := range shape.keys {
			if _, isString := fields[key].(string); !isString {
				matches = false

				break
			}
		}

		if matches {
			return shape
		}
	}

	return nil
}

func indexValue(value any, pattern bool) (string, bool) {
	str, ok := value.(string)
	if !ok {
		return "", false
	}

	if pattern {
		return anchoredLiteral(str)
	}

	return str, true
}

func anchoredLiteral(pattern string) (string, bool) {
	parsed, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return "", false
	}

	parsed = parsed.Simplify()
	if parsed.Op != syntax.OpConcat || len(parsed.Sub) < 3 {
		return "", false
	}

	subs := parsed.Sub
	if subs[0].Op != syntax.OpBeginText || subs[len(subs)-1].Op != syntax.OpEndText {
		return "", false
	}

	var literal []rune

	for _, sub := range subs[1 : len(subs)-1] {
		if sub.Op != syntax.OpLiteral || sub.Flags&syntax.FoldCase != 0 {
			return "", false
		}

		literal = append(literal, sub.Rune...)
	}

	if len(literal) == 0 {
		return "", false
	}

	return string(literal), true
}

// isIndexableInput reports whether a stub's input is a plain equals block --
// the only shape the index can reason about exactly.
func indexableFields(stub *Stub) (map[string]any, bool, bool) {
	if stub.DeclaresStreamMatchers() {
		return nil, false, false
	}

	in := stub.Matchers()[0]
	if len(in.AnyOf) > 0 {
		return nil, false, false
	}

	if len(in.Glob) > 0 {
		return globIndexableFields(in)
	}

	switch {
	case len(in.Matches) > 0:
		if len(in.Equals) > 0 || len(in.Contains) > 0 {
			return nil, false, false
		}

		return in.Matches, true, true
	case len(in.Equals) > 0:
		return in.Equals, false, true
	case len(in.Contains) > 0:
		return in.Contains, false, true
	}

	return nil, false, false
}

func globIndexableFields(in InputData) (map[string]any, bool, bool) {
	if len(in.Equals)+len(in.Contains)+len(in.Matches) > 0 {
		return nil, false, false
	}

	fields := make(map[string]any, len(in.Glob))
	for key, value := range in.Glob {
		pattern, ok := value.(string)
		if !ok {
			return nil, false, false
		}

		literal, ok := globLiteral(pattern)
		if !ok {
			return nil, false, false
		}

		fields[key] = literal
	}

	return fields, false, true
}

func globLiteral(pattern string) (string, bool) {
	if !utf8.ValidString(pattern) || strings.ContainsRune(pattern, utf8.RuneError) {
		return "", false
	}

	chars := []rune(pattern)
	literal := make([]rune, 0, len(chars))

	for i := 0; i < len(chars); {
		char, next, ok := globLiteralRune(chars, i)
		if !ok {
			return "", false
		}

		literal = append(literal, char)
		i = next
	}

	value := string(literal)
	matched, err := path.Match(pattern, value)

	return value, err == nil && matched
}

func globLiteralRune(chars []rune, i int) (rune, int, bool) {
	switch chars[i] {
	case '\\':
		if i+1 == len(chars) {
			return 0, 0, false
		}

		return chars[i+1], i + len(`\x`), true
	case '*', '?':
		return 0, 0, false
	case '[':
		if i+2 >= len(chars) || chars[i+2] != ']' || chars[i+1] == '!' || chars[i+1] == '^' {
			return 0, 0, false
		}

		return chars[i+1], i + len(`[x]`), true
	default:
		return chars[i], i + 1, true
	}
}

// indexStub adds a stub to the per-(service, method) equals index, or to the
// unindexed list when it cannot be indexed.
func (s *storage) indexStub(index uint64, stub *Stub) {
	fields, pattern, shapeKey, ok := indexShapeFor(stub)
	if !ok {
		s.unindexed[index] = append(s.unindexed[index], stub)

		return
	}

	byShape := s.equalsIndex[index]
	if byShape == nil {
		byShape = make(map[uint64][]*equalsIndexShape, 1)
		s.equalsIndex[index] = byShape
	}

	shape := findIndexShape(byShape[shapeKey], fields)
	if shape == nil {
		shape = &equalsIndexShape{
			keys:    indexShapeFields(fields),
			byField: make(map[string]map[string][]*Stub, len(fields)),
		}
		byShape[shapeKey] = append(byShape[shapeKey], shape)
	}

	for key, expected := range fields {
		value, indexable := indexValue(expected, pattern)
		if !indexable {
			continue
		}

		byValue := shape.byField[key]
		if byValue == nil {
			byValue = make(map[string][]*Stub, 1)
			shape.byField[key] = byValue
		}

		byValue[value] = append(byValue[value], stub)
	}
}

// deindexStub reverses indexStub.
func (s *storage) deindexStub(index uint64, stub *Stub) {
	fields, pattern, shapeKey, ok := indexShapeFor(stub)
	if !ok {
		s.unindexed[index] = removeSortedStubByID(s.unindexed[index], stub.ID)
		if len(s.unindexed[index]) == 0 {
			delete(s.unindexed, index)
		}

		return
	}

	byShape, exists := s.equalsIndex[index]
	if !exists {
		return
	}

	shape := findIndexShape(byShape[shapeKey], fields)
	if shape == nil {
		return
	}

	deindexShape(shape, stub, fields, pattern)

	if len(shape.byField) == 0 {
		removeIndexShape(byShape, shapeKey, shape)
	}

	if len(byShape) == 0 {
		delete(s.equalsIndex, index)
	}
}

func removeIndexShape(
	byShape map[uint64][]*equalsIndexShape,
	shapeHash uint64,
	target *equalsIndexShape,
) {
	shapes := slices.DeleteFunc(byShape[shapeHash], func(shape *equalsIndexShape) bool {
		return shape == target
	})
	if len(shapes) == 0 {
		delete(byShape, shapeHash)
	} else {
		byShape[shapeHash] = shapes
	}
}

func deindexShape(shape *equalsIndexShape, stub *Stub, fields map[string]any, pattern bool) {
	for key, expected := range fields {
		value, indexable := indexValue(expected, pattern)
		if !indexable {
			continue
		}

		byValue := shape.byField[key]

		byValue[value] = removeSortedStubByID(byValue[value], stub.ID)
		if len(byValue[value]) == 0 {
			delete(byValue, value)
		}

		if len(byValue) == 0 {
			delete(shape.byField, key)
		}
	}
}

// indexedCandidates returns a safe candidate superset, with one narrow posting
// per matcher shape, or ok=false when the index cannot be used.
func (s *storage) indexedCandidates(indexes []uint64, queryData map[string]any) ([]*Stub, bool) {
	if len(queryData) == 0 {
		return nil, false
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	var (
		candidates []*Stub
		usable     bool
	)

	for _, index := range indexes {
		candidates = append(candidates, s.unindexed[index]...)

		byShape, exists := s.equalsIndex[index]
		if !exists {
			continue
		}

		usable = true

		for _, shapes := range byShape {
			for _, shape := range shapes {
				candidates = append(candidates, narrowestShapePosting(shape, queryData)...)
			}
		}
	}

	if !usable {
		return nil, false
	}

	return candidates, true
}

func narrowestShapePosting(shape *equalsIndexShape, queryData map[string]any) []*Stub {
	var narrowest []*Stub

	for _, key := range shape.keys {
		queryValue, exists := findValueWithVariations(queryData, key)
		if !exists {
			return nil
		}

		value, probeable := indexProbeValue(queryValue)
		if !probeable {
			continue
		}

		posting := shape.byField[key][value]
		if len(posting) == 0 {
			return nil
		}

		if narrowest == nil || len(posting) < len(narrowest) {
			narrowest = posting
		}
	}

	return narrowest
}

func indexProbeValue(value any) (string, bool) {
	if str, isString := value.(string); isString {
		return str, true
	}

	switch value.(type) {
	case nil, bool, map[string]any, []any:
		return "", false
	}

	return deeply.Stringify(value)
}
