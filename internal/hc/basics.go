// Package hc is the pure logic of the export health-certificate organiser:
// establishment approvals, the tests a destination asks for, the readiness of
// each consignment, the application text, and the register of issued
// certificates. Nothing here touches the disk, the network or the clock except
// through values the caller passes in.
package hc

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Date is a calendar day written YYYY-MM-DD. An empty Date means "not recorded",
// and every check treats it as unknown rather than as a day.
type Date string

// ParseDate checks a typed date and returns it in canonical form.
func ParseDate(s string) (Date, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return "", fmt.Errorf("%q is not a date written as YYYY-MM-DD", s)
	}
	return Date(t.Format("2006-01-02")), nil
}

// DateOf is the calendar day of t in its own location.
func DateOf(t time.Time) Date { return Date(t.Format("2006-01-02")) }

func (d Date) time() time.Time {
	t, _ := time.Parse("2006-01-02", string(d))
	return t
}

// dayOf is the calendar day of an RFC 3339 stamp, in the stamp's own offset;
// "" when the stamp cannot be read.
func dayOf(stamp string) Date {
	t, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		return ""
	}
	return DateOf(t)
}

// notAfterToday refuses a date that has not happened yet at the moment of entry.
func notAfterToday(what string, d Date, now string) error {
	today := dayOf(now)
	if today == "" {
		return fmt.Errorf("the tool's clock gave no date (%q)", now)
	}
	if d.After(today) {
		return fmt.Errorf("%s %s is after today (%s): record it once it has happened", what, d, today)
	}
	return nil
}

// Known says whether a day was recorded.
func (d Date) Known() bool { return d != "" }

// AddDays moves the date by n calendar days.
func (d Date) AddDays(n int) Date { return DateOf(d.time().AddDate(0, 0, n)) }

// DaysUntil counts calendar days from d to other (negative when other is earlier).
func (d Date) DaysUntil(other Date) int {
	return int(other.time().Sub(d.time()).Hours() / 24)
}

// Before and After compare two known dates.
func (d Date) Before(o Date) bool { return d < o }
func (d Date) After(o Date) bool  { return d > o }

// Key folds a typed name or number so that "SB 12/345", "sb12345" and
// "SB-12345" are the same thing. Case, spaces and punctuation are dropped.
func Key(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// digits keeps only the digits, used to spot look-alikes such as "SB1234" and "1234".
func digits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ---------- quantities ----------

// ErrNumber is wrapped by every refusal of a typed number.
var ErrNumber = errors.New("not a number this tool accepts")

// stripGrouping accepts a comma only as a well-formed thousands separator:
// international grouping (1,234,567) or Indian grouping (12,34,567). Anything
// else - a decimal comma, a misplaced group - is refused with what was typed.
func stripGrouping(s string) (string, error) {
	if !strings.Contains(s, ",") {
		return s, nil
	}
	whole, frac, hasFrac := strings.Cut(s, ".")
	groups := strings.Split(whole, ",")
	bad := fmt.Errorf("%w: %q - a comma is read only as a thousands separator (100,000 or 1,00,000); write a decimal with a point", ErrNumber, s)
	if len(groups[0]) < 1 || len(groups[0]) > 3 {
		return "", bad
	}
	last := groups[len(groups)-1]
	if len(last) != 3 {
		return "", bad
	}
	middle := groups[1 : len(groups)-1]
	intl, indian := len(groups[0]) <= 3, len(groups[0]) <= 2
	for _, g := range middle {
		if len(g) != 3 {
			intl = false
		}
		if len(g) != 2 {
			indian = false
		}
	}
	if len(middle) == 0 {
		indian = len(groups[0]) <= 3 // 1,000 and 100,000 read the same in both systems
	}
	if !intl && !indian {
		return "", bad
	}
	out := strings.Join(groups, "")
	if hasFrac {
		out += "." + frac
	}
	return out, nil
}

// ParseKg reads a net weight in kilograms with at most three decimals and
// returns whole grams, so no binary fraction ever enters a total.
func ParseKg(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("%w: the weight is empty", ErrNumber)
	}
	plain, err := stripGrouping(s)
	if err != nil {
		return 0, err
	}
	whole, frac, _ := strings.Cut(plain, ".")
	if whole == "" {
		whole = "0"
	}
	if len(frac) > 3 {
		return 0, fmt.Errorf("%w: %q has more than three decimals; this tool keeps weight to the gram", ErrNumber, s)
	}
	for _, part := range []string{whole, frac} {
		for _, r := range part {
			if r < '0' || r > '9' {
				return 0, fmt.Errorf("%w: %q", ErrNumber, s)
			}
		}
	}
	kg, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || kg > 1_000_000_000 {
		return 0, fmt.Errorf("%w: %q is out of range", ErrNumber, s)
	}
	frac = (frac + "000")[:3]
	g, _ := strconv.ParseInt(frac, 10, 64)
	return kg*1000 + g, nil
}

// ParseCount reads a whole count (packages, cartons).
func ParseCount(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("%w: the count is empty", ErrNumber)
	}
	plain, err := stripGrouping(s)
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseInt(plain, 10, 64)
	if err != nil || n < 0 || n > 1_000_000_000 {
		return 0, fmt.Errorf("%w: %q is not a whole count", ErrNumber, s)
	}
	return n, nil
}

// FormatKg writes grams back as kilograms with three decimals and
// international grouping: 12500250 -> "12,500.250 kg".
func FormatKg(grams int64) string {
	sign := ""
	if grams < 0 {
		sign, grams = "-", -grams
	}
	return fmt.Sprintf("%s%s.%03d kg", sign, group(grams/1000), grams%1000)
}

func group(n int64) string {
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
