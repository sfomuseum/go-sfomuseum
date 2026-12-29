package re

import (
	"regexp"
)

// PATTERN_MY matches numeric month/year date strings with an optional circa prefix.
const PATTERN_MY string = `^(?i)(c\.?\s*)?(\d+)/(\-?\d{4}).*`

// PATTERN_MY_LONGFORM matches long-form month name and four-digit year date strings.
const PATTERN_MY_LONGFORM string = `^(January|February|March|April|May|June|July|August|September|October|November|December)\s+(\d{4}).*`

// PATTERN_MDY matches numeric month/day/year date strings with an optional circa prefix.
const PATTERN_MDY string = `^(?i)(c\.?\s*)?(\d+)/(\d+)/(\-?\d{4}).*`

// PATTERN_EARLY matches "early" decade strings (for example "early 1950s") with an optional circa prefix.
const PATTERN_EARLY string = `^(?i)(c\.?\s*)?early\s+(\-?\d{4})s.*`

// PATTERN_MID matches "mid" decade strings (for example "mid 1950s") with an optional circa prefix.
const PATTERN_MID string = `^(?i)(c\.?\s*)?mid\s+(\-?\d{4})s.*`

// PATTERN_LATE matches "late" decade strings (for example "late 1950s") with an optional circa prefix.
const PATTERN_LATE string = `^(?i)(c\.?\s*)?late\s+(\-?\d{4})s.*`

// PATTERN_DECADE matches decade strings (for example "1980s") with an optional circa prefix.
const PATTERN_DECADE string = `^(?i)(c\.?\s*)?(\d{3})0s.*$`

// PATTERN_RANGE matches four-digit year range strings separated by a hyphen with an optional circa prefix.
const PATTERN_RANGE string = `^(?i)(c\.?\s*)?(\-?\d{4})(?:\s+)?\-(?:\s+)?(\-?\d{4}).*`

// PATTERN_YYYY matches four-digit year strings with optional circa prefix and negative sign.
const PATTERN_YYYY string = `^(?i)(c\.?\s*)?(\-?)(\d{4}).*`

// PATTERN_MDYHUMAN matches human-readable month-day-year strings (for example "Jan 2, 2006").
const PATTERN_MDYHUMAN string = `(?i)(\w+)\s+(\d{1,2})\,?\s+(\-?\d{4}).*`

// MY is the compiled regular expression for PATTERN_MY.
var MY *regexp.Regexp

// MY_LONGFORM is the compiled regular expression for PATTERN_MY_LONGFORM.
var MY_LONGFORM *regexp.Regexp

// MDY is the compiled regular expression for PATTERN_MDY.
var MDY *regexp.Regexp

// EARLY is the compiled regular expression for PATTERN_EARLY.
var EARLY *regexp.Regexp

// MID is the compiled regular expression for PATTERN_MID.
var MID *regexp.Regexp

// LATE is the compiled regular expression for PATTERN_LATE.
var LATE *regexp.Regexp

// DECADE is the compiled regular expression for PATTERN_DECADE.
var DECADE *regexp.Regexp

// RANGE is the compiled regular expression for PATTERN_RANGE.
var RANGE *regexp.Regexp

// YYYY is the compiled regular expression for PATTERN_YYYY.
var YYYY *regexp.Regexp

// MDYHUMAN is the compiled regular expression for PATTERN_MDYHUMAN.
var MDYHUMAN *regexp.Regexp

func init() {

	MY = regexp.MustCompile(PATTERN_MY)

	MY_LONGFORM = regexp.MustCompile(PATTERN_MY_LONGFORM)

	MDY = regexp.MustCompile(PATTERN_MDY)

	EARLY = regexp.MustCompile(PATTERN_EARLY)

	MID = regexp.MustCompile(PATTERN_MID)

	LATE = regexp.MustCompile(PATTERN_LATE)

	DECADE = regexp.MustCompile(PATTERN_DECADE)

	RANGE = regexp.MustCompile(PATTERN_RANGE)

	YYYY = regexp.MustCompile(PATTERN_YYYY)

	MDYHUMAN = regexp.MustCompile(PATTERN_MDYHUMAN)
}
