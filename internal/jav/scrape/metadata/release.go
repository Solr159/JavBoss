package metadata

const (
	secondsPerDay                = 24 * 60 * 60
	providerReleaseToleranceDays = 10
)

// MatchesReleaseDate compares UTC calendar days strictly for local records.
func MatchesReleaseDate(actual int64, expected ...int64) bool {
	days, ok := releaseDistance(actual, expected...)
	return ok && days == 0
}

// MatchesProviderReleaseDate allows up to ten UTC calendar days of source variation.
func MatchesProviderReleaseDate(actual int64, expected ...int64) bool {
	days, ok := releaseDistance(actual, expected...)
	return ok && days <= providerReleaseToleranceDays
}

// An omitted date permits any result. An explicit date requires two known dates.
func releaseDistance(actual int64, expected ...int64) (int64, bool) {
	if len(expected) == 0 {
		return 0, true
	}
	if len(expected) != 1 || expected[0] <= 0 || actual <= 0 {
		return 0, false
	}
	days := actual/secondsPerDay - expected[0]/secondsPerDay
	if days < 0 {
		days = -days
	}
	return days, true
}

// ReleaseDateSelection ranks same-code candidates, preserving source order on ties.
type ReleaseDateSelection struct {
	found bool
	days  int64
}

// Consider reports whether this candidate should replace the previous choice.
func (s *ReleaseDateSelection) Consider(actual int64, expected ...int64) bool {
	days, ok := releaseDistance(actual, expected...)
	if !ok || days > providerReleaseToleranceDays || (s.found && days >= s.days) {
		return false
	}
	s.found, s.days = true, days
	return true
}

// Exact also stops at the first candidate when no date was requested.
func (s ReleaseDateSelection) Exact() bool { return s.found && s.days == 0 }
