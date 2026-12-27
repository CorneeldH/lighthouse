package waitdate

import (
	"errors"
	"fmt"
	"time"
)

// Today is the calendar date of now in loc, as YYYY-MM-DD. Production passes time.Local.
func Today(now time.Time, loc *time.Location) string {
	return now.In(loc).Format(dateLayout)
}

// ParseDate checks that s is a plain YYYY-MM-DD that is not before today, and returns it.
func ParseDate(s, today string) (string, error) {
	if !validDate(s) {
		return "", fmt.Errorf("waitdate: %q is not a date in the form YYYY-MM-DD", s)
	}
	if s < today {
		return "", fmt.Errorf("waitdate: %s is in the past (today is %s)", s, today)
	}
	return s, nil
}

// Validate turns the --until and --check-on options into a Wait. untilSet and checkOnSet say
// whether the option was given at all, so an empty value is an error, not "not given". With
// neither given it reports set=false and no error. A date is only allowed on blocked_external.
func Validate(until, checkOn string, untilSet, checkOnSet bool, key, today string) (w Wait, set bool, err error) {
	if !untilSet && !checkOnSet {
		return Wait{}, false, nil
	}
	if untilSet && checkOnSet {
		return Wait{}, false, errors.New("waitdate: give --until or --check-on, not both")
	}
	if key != "blocked_external" {
		return Wait{}, false, fmt.Errorf("waitdate: --until and --check-on only go with blocked_external, not %s", key)
	}
	form, value := FormUntil, until
	if checkOnSet {
		form, value = FormCheckOn, checkOn
	}
	date, err := ParseDate(value, today)
	if err != nil {
		return Wait{}, false, err
	}
	return Wait{Form: form, Date: date}, true, nil
}
