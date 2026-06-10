package scheduler

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

type cronExpression struct {
	seconds           fieldSet
	minutes           fieldSet
	hours             fieldSet
	days              fieldSet
	months            fieldSet
	weekdays          fieldSet
	years             fieldSet
	hasYear           bool
	anyDay            bool
	anyWeekday        bool
	lastDay           bool
	lastWeekday       bool
	nearestWeekdayDay int
	nthWeekday        int
	nthWeekdayOrdinal int
	lastWeekdayOfWeek int
}

type fieldSet map[int]bool

func parseCronExpression(expr string) (*cronExpression, error) {
	fields := strings.Fields(expr)
	if len(fields) != 6 && len(fields) != 7 {
		return nil, fmt.Errorf("cron requires 6 or 7 fields")
	}
	seconds, err := parseCronField(fields[0], 0, 59, false, nil)
	if err != nil {
		return nil, fmt.Errorf("seconds: %w", err)
	}
	minutes, err := parseCronField(fields[1], 0, 59, false, nil)
	if err != nil {
		return nil, fmt.Errorf("minutes: %w", err)
	}
	hours, err := parseCronField(fields[2], 0, 23, false, nil)
	if err != nil {
		return nil, fmt.Errorf("hours: %w", err)
	}
	days, lastDay, lastWeekday, nearestWeekdayDay, err := parseDayOfMonthField(fields[3])
	if err != nil {
		return nil, fmt.Errorf("days: %w", err)
	}
	months, err := parseCronField(fields[4], 1, 12, false, monthAliases)
	if err != nil {
		return nil, fmt.Errorf("months: %w", err)
	}
	weekdays, nthWeekday, nthWeekdayOrdinal, lastWeekdayOfWeek, err := parseDayOfWeekField(fields[5])
	if err != nil {
		return nil, fmt.Errorf("weekdays: %w", err)
	}
	weekdays = quartzWeekdays(weekdays)
	cron := &cronExpression{
		seconds:           seconds,
		minutes:           minutes,
		hours:             hours,
		days:              days,
		months:            months,
		weekdays:          weekdays,
		anyDay:            isAnyCronField(fields[3]),
		anyWeekday:        isAnyCronField(fields[5]),
		lastDay:           lastDay,
		lastWeekday:       lastWeekday,
		nearestWeekdayDay: nearestWeekdayDay,
		nthWeekday:        nthWeekday,
		nthWeekdayOrdinal: nthWeekdayOrdinal,
		lastWeekdayOfWeek: lastWeekdayOfWeek,
	}
	if len(fields) == 7 {
		years, err := parseCronField(fields[6], 1970, 2099, false, nil)
		if err != nil {
			return nil, fmt.Errorf("years: %w", err)
		}
		cron.years = years
		cron.hasYear = true
	}
	return cron, nil
}

func parseDayOfMonthField(expr string) (fieldSet, bool, bool, int, error) {
	text := strings.TrimSpace(expr)
	if strings.EqualFold(text, "L") {
		return fullFieldSet(1, 31), true, false, 0, nil
	}
	if strings.EqualFold(text, "LW") {
		return fullFieldSet(1, 31), false, true, 0, nil
	}
	if strings.HasSuffix(strings.ToUpper(text), "W") {
		dayText := strings.TrimSuffix(strings.ToUpper(text), "W")
		day, err := parseCronNumber(dayText, 1, 31, nil)
		if err != nil {
			return nil, false, false, 0, err
		}
		return fullFieldSet(1, 31), false, false, day, nil
	}
	values, err := parseCronField(expr, 1, 31, true, nil)
	return values, false, false, 0, err
}

func parseDayOfWeekField(expr string) (fieldSet, int, int, int, error) {
	text := strings.TrimSpace(expr)
	if strings.HasSuffix(strings.ToUpper(text), "L") && !strings.EqualFold(text, "L") {
		weekdayText := strings.TrimSuffix(strings.ToUpper(text), "L")
		weekday, err := parseCronNumber(weekdayText, 0, 7, weekdayAliases)
		if err != nil {
			return nil, 0, 0, -1, err
		}
		values := quartzWeekdays(fieldSet{weekday: true})
		for mapped := range values {
			return fullFieldSet(0, 7), 0, 0, mapped, nil
		}
		return nil, 0, 0, -1, fmt.Errorf("invalid weekday %q", weekdayText)
	}
	weekdayText, ordinalText, hasNth := strings.Cut(text, "#")
	if !hasNth {
		values, err := parseCronField(expr, 0, 7, true, weekdayAliases)
		return values, 0, 0, -1, err
	}
	weekday, err := parseCronNumber(weekdayText, 0, 7, weekdayAliases)
	if err != nil {
		return nil, 0, 0, -1, err
	}
	ordinal, err := strconv.Atoi(strings.TrimSpace(ordinalText))
	if err != nil || ordinal < 1 || ordinal > 5 {
		return nil, 0, 0, -1, fmt.Errorf("invalid nth weekday %q", ordinalText)
	}
	values := quartzWeekdays(fieldSet{weekday: true})
	for mapped := range values {
		return fullFieldSet(0, 7), mapped, ordinal, -1, nil
	}
	return nil, 0, 0, -1, fmt.Errorf("invalid weekday %q", weekdayText)
}

func parseCronField(expr string, min int, max int, allowQuestion bool, aliases map[string]int) (fieldSet, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return nil, fmt.Errorf("empty field")
	}
	if allowQuestion && expr == "?" {
		return fullFieldSet(min, max), nil
	}
	values := fieldSet{}
	for _, part := range strings.Split(expr, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, fmt.Errorf("empty list item")
		}
		base, stepText, hasStep := strings.Cut(part, "/")
		step := 1
		if hasStep {
			parsed, err := strconv.Atoi(stepText)
			if err != nil || parsed <= 0 {
				return nil, fmt.Errorf("invalid step %q", stepText)
			}
			step = parsed
		}
		rangeValues, err := cronRangeValues(base, min, max, allowQuestion, hasStep, step, aliases)
		if err != nil {
			return nil, err
		}
		for _, value := range rangeValues {
			values[value] = true
		}
	}
	if len(values) == 0 {
		return nil, fmt.Errorf("no values")
	}
	return values, nil
}

func cronRangeValues(expr string, min int, max int, allowQuestion bool, stepped bool, step int, aliases map[string]int) ([]int, error) {
	if expr == "*" || (allowQuestion && expr == "?") {
		return cronLinearRangeValues(min, max, step), nil
	}
	startText, endText, hasRange := strings.Cut(expr, "-")
	if !hasRange {
		value, err := parseCronNumber(expr, min, max, aliases)
		if err != nil {
			return nil, err
		}
		if stepped {
			return cronLinearRangeValues(value, max, step), nil
		}
		return []int{value}, nil
	}
	start, err := parseCronNumber(startText, min, max, aliases)
	if err != nil {
		return nil, err
	}
	end, err := parseCronNumber(endText, min, max, aliases)
	if err != nil {
		return nil, err
	}
	if end >= start {
		return cronLinearRangeValues(start, end, step), nil
	}
	return cronOverflowRangeValues(expr, start, end, min, max, step)
}

func cronLinearRangeValues(start int, end int, step int) []int {
	values := []int{}
	for value := start; value <= end; value += step {
		values = append(values, value)
	}
	return values
}

func cronOverflowRangeValues(expr string, start int, end int, min int, max int, step int) ([]int, error) {
	if min == 1970 && max == 2099 {
		return nil, fmt.Errorf("range %q ends before it starts", expr)
	}
	modulus := max + 1
	oneIndexed := min > 0
	if oneIndexed {
		modulus = max
	}
	if min == 0 && max == 7 {
		modulus = 7
		oneIndexed = true
	}
	values := []int{}
	for value := start; value <= end+modulus; value += step {
		wrapped := value % modulus
		if oneIndexed && wrapped == 0 {
			wrapped = modulus
		}
		values = append(values, wrapped)
	}
	return values, nil
}

func parseCronNumber(expr string, min int, max int, aliases map[string]int) (int, error) {
	text := strings.TrimSpace(expr)
	if value, ok, err := parseCalendarNumber(text, min, max, aliases); ok || err != nil {
		return value, err
	}
	if value, ok := aliases[strings.ToUpper(text)]; ok {
		return value, nil
	}
	value, err := strconv.Atoi(text)
	if err != nil {
		return 0, fmt.Errorf("invalid number %q", expr)
	}
	if value < min || value > max {
		return 0, fmt.Errorf("value %d outside %d-%d", value, min, max)
	}
	return value, nil
}

func parseCalendarNumber(expr string, min int, max int, aliases map[string]int) (int, bool, error) {
	if !strings.HasSuffix(strings.ToUpper(expr), "C") {
		return 0, false, nil
	}
	base := strings.TrimSpace(expr[:len(expr)-1])
	if base == "" {
		return min, true, nil
	}
	value, err := parseCronNumber(base, min, max, aliases)
	if err != nil {
		return 0, true, err
	}
	return value, true, nil
}

func fullFieldSet(min int, max int) fieldSet {
	values := fieldSet{}
	for value := min; value <= max; value++ {
		values[value] = true
	}
	return values
}

func isAnyCronField(expr string) bool {
	expr = strings.TrimSpace(expr)
	return expr == "*" || expr == "?"
}

func (c cronExpression) next(after time.Time) (time.Time, bool) {
	minAfter := after.Add(time.Second).Truncate(time.Second)
	startDay := time.Date(minAfter.Year(), minAfter.Month(), minAfter.Day(), 0, 0, 0, 0, minAfter.Location())
	deadline := minAfter.AddDate(1, 0, 0)
	hours := sortedFieldValues(c.hours, 0, 23)
	minutes := sortedFieldValues(c.minutes, 0, 59)
	seconds := sortedFieldValues(c.seconds, 0, 59)
	for day := startDay; !day.After(deadline); day = day.AddDate(0, 0, 1) {
		if !c.matchesDate(day) {
			continue
		}
		for _, hour := range hours {
			for _, minute := range minutes {
				for _, second := range seconds {
					candidate := time.Date(day.Year(), day.Month(), day.Day(), hour, minute, second, 0, minAfter.Location())
					if candidate.Before(minAfter) {
						continue
					}
					return candidate, true
				}
			}
		}
	}
	return time.Time{}, false
}

func (c cronExpression) matches(value time.Time) bool {
	if c.hasYear && !c.years[value.Year()] {
		return false
	}
	if !c.months[int(value.Month())] || !c.hours[value.Hour()] || !c.minutes[value.Minute()] || !c.seconds[value.Second()] {
		return false
	}
	return c.matchesDate(value)
}

func (c cronExpression) matchesDate(value time.Time) bool {
	if c.hasYear && !c.years[value.Year()] {
		return false
	}
	if !c.months[int(value.Month())] {
		return false
	}
	dayMatches := c.days[value.Day()]
	if c.lastDay {
		dayMatches = value.Day() == lastDayOfMonth(value)
	} else if c.lastWeekday {
		dayMatches = value.Day() == lastWeekdayOfMonth(value.Year(), value.Month(), value.Location())
	} else if c.nearestWeekdayDay > 0 {
		dayMatches = value.Day() == nearestWeekdayOfMonth(value.Year(), value.Month(), c.nearestWeekdayDay, value.Location())
	}
	weekdayMatches := c.weekdays[int(value.Weekday())]
	if c.nthWeekdayOrdinal > 0 {
		weekdayMatches = int(value.Weekday()) == c.nthWeekday && nthWeekdayOfMonth(value) == c.nthWeekdayOrdinal
	} else if c.lastWeekdayOfWeek >= 0 {
		weekdayMatches = int(value.Weekday()) == c.lastWeekdayOfWeek && value.Day()+7 > lastDayOfMonth(value)
	}
	switch {
	case c.anyDay && c.anyWeekday:
		return true
	case c.anyDay:
		return weekdayMatches
	case c.anyWeekday:
		return dayMatches
	default:
		return dayMatches && weekdayMatches
	}
}

func lastDayOfMonth(value time.Time) int {
	return time.Date(value.Year(), value.Month()+1, 0, 0, 0, 0, 0, value.Location()).Day()
}

func nearestWeekdayOfMonth(year int, month time.Month, day int, location *time.Location) int {
	last := time.Date(year, month+1, 0, 0, 0, 0, 0, location).Day()
	if day > last {
		day = last
	}
	candidate := time.Date(year, month, day, 0, 0, 0, 0, location)
	switch candidate.Weekday() {
	case time.Saturday:
		if day == 1 {
			return 3
		}
		return day - 1
	case time.Sunday:
		if day == last {
			return day - 2
		}
		return day + 1
	default:
		return day
	}
}

func lastWeekdayOfMonth(year int, month time.Month, location *time.Location) int {
	last := time.Date(year, month+1, 0, 0, 0, 0, 0, location)
	switch last.Weekday() {
	case time.Saturday:
		return last.Day() - 1
	case time.Sunday:
		return last.Day() - 2
	default:
		return last.Day()
	}
}

func nthWeekdayOfMonth(value time.Time) int {
	return ((value.Day() - 1) / 7) + 1
}

func sortedFieldValues(values fieldSet, min int, max int) []int {
	sorted := make([]int, 0, len(values))
	for value := min; value <= max; value++ {
		if values[value] {
			sorted = append(sorted, value)
		}
	}
	return sorted
}

func quartzWeekdays(values fieldSet) fieldSet {
	mapped := fieldSet{}
	for value := range values {
		switch value {
		case 0, 1:
			mapped[0] = true
		default:
			mapped[value-1] = true
		}
	}
	return mapped
}

var monthAliases = map[string]int{
	"JAN": 1,
	"FEB": 2,
	"MAR": 3,
	"APR": 4,
	"MAY": 5,
	"JUN": 6,
	"JUL": 7,
	"AUG": 8,
	"SEP": 9,
	"OCT": 10,
	"NOV": 11,
	"DEC": 12,
}

var weekdayAliases = map[string]int{
	"SUN": 1,
	"MON": 2,
	"TUE": 3,
	"WED": 4,
	"THU": 5,
	"FRI": 6,
	"SAT": 7,
}
