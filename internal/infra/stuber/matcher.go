package stuber

import "github.com/bavix/gripmock/v3/internal/infra/deeply"

// matchHeaders checks if query headers match stub headers.
func matchHeaders(queryHeaders map[string]any, stubHeaders InputHeader) bool {
	if !matchMatcherSet(queryHeaders, stubHeaders.Equals, stubHeaders.Contains,
		stubHeaders.Matches, stubHeaders.Glob, false) {
		return false
	}

	if len(stubHeaders.AnyOf) == 0 {
		return true
	}

	for i := range stubHeaders.AnyOf {
		alt := &stubHeaders.AnyOf[i]
		if matchMatcherSet(queryHeaders, alt.Equals, alt.Contains, alt.Matches, alt.Glob, false) {
			return true
		}
	}

	return false
}

// matchInput checks if query data matches stub input.
func matchInput(queryData map[string]any, stubInput InputData) bool {
	if !matchMatcherSet(queryData, stubInput.Equals, stubInput.Contains,
		stubInput.Matches, stubInput.Glob, stubInput.IgnoreArrayOrder) {
		return false
	}

	if len(stubInput.AnyOf) == 0 {
		return true
	}

	for i := range stubInput.AnyOf {
		alt := &stubInput.AnyOf[i]
		if matchMatcherSet(queryData, alt.Equals, alt.Contains, alt.Matches, alt.Glob, alt.IgnoreArrayOrder) {
			return true
		}
	}

	return false
}

func matchMatcherSet(
	query, equalsMatcher, containsMatcher, regexMatcher, globMatcher map[string]any,
	ignoreArrayOrder bool,
) bool {
	return equals(equalsMatcher, query, ignoreArrayOrder) &&
		contains(containsMatcher, query) &&
		matches(regexMatcher, query) &&
		globMatch(globMatcher, query)
}

// rankHeaders ranks query headers against stub headers.
func rankHeaders(queryHeaders map[string]any, stubHeaders InputHeader) float64 {
	if stubHeaders.Len() == 0 {
		return 0
	}

	base := rankMatcherSet(queryHeaders, stubHeaders.Equals, stubHeaders.Contains,
		stubHeaders.Matches, stubHeaders.Glob)

	if len(stubHeaders.AnyOf) == 0 {
		return base
	}

	best := 0.0

	for i := range stubHeaders.AnyOf {
		alt := &stubHeaders.AnyOf[i]
		r := rankMatcherSet(queryHeaders, alt.Equals, alt.Contains, alt.Matches, alt.Glob)

		if r > best {
			best = r
		}
	}

	return base + best
}

// rankInput ranks query data against stub input.
func rankInput(queryData map[string]any, stubInput InputData) float64 {
	base := rankMatcherSet(queryData, stubInput.Equals, stubInput.Contains,
		stubInput.Matches, stubInput.Glob)

	if len(stubInput.AnyOf) == 0 {
		return base
	}

	best := 0.0

	for i := range stubInput.AnyOf {
		alt := &stubInput.AnyOf[i]
		r := rankMatcherSet(queryData, alt.Equals, alt.Contains, alt.Matches, alt.Glob)

		if r > best {
			best = r
		}
	}

	return base + best
}

func rankMatcherSet(
	query, equalsMatcher, containsMatcher, regexMatcher, globMatcher map[string]any,
) float64 {
	return deeply.RankMatch(equalsMatcher, query) +
		deeply.RankMatch(containsMatcher, query) +
		deeply.RankMatch(regexMatcher, query) +
		rankGlob(globMatcher, query)
}
