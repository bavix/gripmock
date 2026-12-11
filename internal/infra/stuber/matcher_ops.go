package stuber

import (
	"errors"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/bavix/gripmock/v3/internal/infra/deeply"
)

var errFail = errors.New("glob match failed")

// contains checks if the expected map is a subset of the actual value.
//
// It returns true if the expected map is a subset of the actual value,
// otherwise false.
func contains(expected map[string]any, actual any) bool {
	if len(expected) == 0 {
		return true
	}

	return deeply.ContainsIgnoreArrayOrder(expected, actual)
}

// matches checks if the expected map matches the actual value using regular expressions.
//
// It returns true if the expected map matches the actual value using regular expressions,
// otherwise false.
func matches(expected map[string]any, actual any) bool {
	if len(expected) == 0 {
		return true
	}

	return deeply.MatchesIgnoreArrayOrder(expected, actual)
}

// globMatch checks if the expected map matches the actual value using glob patterns.
//
// It returns true if all glob patterns match, otherwise false.
// Supports nested map traversal for matching at any depth.
func globMatch(expected map[string]any, actual any) bool {
	if len(expected) == 0 {
		return true
	}

	actualMap, ok := actual.(map[string]any)
	if !ok {
		return false
	}

	for key, pattern := range expected {
		// Use the same snake_case/camelCase key resolution as equals, so a glob
		// keyed user_id matches a query field serialized as userId.
		actualValue, exists := findValueWithVariations(actualMap, key)
		if !exists {
			return false
		}

		err := matchGlobValue(pattern, actualValue)
		if err != nil {
			return false
		}
	}

	return true
}

// matchGlobValue matches a pattern against a value, supporting nested maps.
func matchGlobValue(pattern, actual any) error {
	patternStr, isStringPattern := pattern.(string)
	actualStr, isStringActual := actual.(string)

	if isStringPattern && isStringActual {
		return matchGlobString(patternStr, actualStr)
	}

	patternMap, isPatternMap := pattern.(map[string]any)
	actualMap, isActualMap := actual.(map[string]any)

	if isPatternMap && isActualMap {
		for key, pat := range patternMap {
			act, exists := actualMap[key]
			if !exists {
				return errFail
			}

			err := matchGlobValue(pat, act)
			if err != nil {
				return err
			}
		}

		return nil
	}

	return errFail
}

func matchGlobString(pattern, value string) error {
	if matched, handled := simpleGlobMatch(pattern, value); handled {
		if matched {
			return nil
		}

		return errFail
	}

	matched, err := path.Match(pattern, value)
	if err == nil && matched {
		return nil
	}

	return errFail
}

func simpleGlobMatch(pattern, value string) (bool, bool) {
	if !utf8.ValidString(pattern) || !utf8.ValidString(value) {
		return false, false
	}

	if !strings.ContainsAny(pattern, "*?[\\") {
		return pattern == value, true
	}

	prefix, char, ok := globSingletonClassSuffix(pattern)
	if !ok {
		return false, false
	}

	return len(value) == len(prefix)+1 && strings.HasPrefix(value, prefix) && value[len(prefix)] == char, true
}

func globSingletonClassSuffix(pattern string) (string, byte, bool) {
	classStart := len(pattern) - len("[x]")
	if classStart < 0 || pattern[classStart] != '[' || pattern[len(pattern)-1] != ']' {
		return "", 0, false
	}

	char := pattern[classStart+1]
	if char >= utf8.RuneSelf || strings.ContainsRune("/!^]-", rune(char)) {
		return "", 0, false
	}

	if strings.ContainsAny(pattern[:classStart], "*?[\\") {
		return "", 0, false
	}

	return pattern[:classStart], char, true
}

// rankGlob calculates rank for glob pattern matching.
func rankGlob(expected map[string]any, actual any) float64 {
	if len(expected) == 0 {
		return 0
	}

	return rankGlobValue(expected, actual)
}

func rankGlobValue(pattern, actual any) float64 {
	patternStr, isStringPattern := pattern.(string)
	actualStr, isStringActual := actual.(string)

	if isStringPattern && isStringActual {
		return rankGlobString(patternStr, actualStr)
	}

	patternMap, isPatternMap := pattern.(map[string]any)
	actualMap, isActualMap := actual.(map[string]any)

	if isPatternMap && isActualMap {
		var rank float64

		for key, pat := range patternMap {
			act, exists := actualMap[key]
			if !exists {
				continue
			}

			rank += rankGlobValue(pat, act)
		}

		return rank
	}

	return 0
}

func rankGlobString(pattern, value string) float64 {
	if matched, handled := simpleGlobMatch(pattern, value); handled {
		if matched {
			return 1.0
		}

		return 0
	}

	matched, err := path.Match(pattern, value)
	if err == nil && matched {
		return 1.0
	}

	return 0
}
