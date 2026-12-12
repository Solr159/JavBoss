package metadata

// MatchesReleaseDate compares UTC calendar days. Omitting the date permits any
// result, but an explicitly supplied unknown date must never match.
func MatchesReleaseDate(actual int64, expected ...int64) bool {
	const secondsPerDay = 24 * 60 * 60
	return len(expected) == 0 || (len(expected) == 1 && expected[0] > 0 &&
		actual > 0 && actual/secondsPerDay == expected[0]/secondsPerDay)
}
