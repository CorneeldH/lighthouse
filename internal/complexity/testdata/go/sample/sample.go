// Package sample is a fixture for the complexity measurement.
package sample

// Flat has no branches.
func Flat(n int) int {
	return n + 1
}

// Nested has three nested ifs in a for.
func Nested(n int) int {
	for i := 0; i < n; i++ {
		if i > 1 {
			if i > 2 {
				if i > 3 {
					n--
				}
			}
		}
	}
	return n
}

// Ignored has the body of Nested, with every ignore directive.
//
//gocognit:ignore
//gocyclo:ignore
//nolint:gocognit,gocyclo
func Ignored(n int) int {
	for i := 0; i < n; i++ {
		if i > 1 {
			if i > 2 {
				if i > 3 {
					n--
				}
			}
		}
	}
	return n
}

// OverHard is over both hard limits.
func OverHard(n int) int {
	switch n {
	case 0:
		n++
	case 1:
		n++
	case 2:
		n++
	case 3:
		n++
	case 4:
		n++
	case 5:
		n++
	case 6:
		n++
	case 7:
		n++
	case 8:
		n++
	case 9:
		n++
	case 10:
		n++
	case 11:
		n++
	case 12:
		n++
	case 13:
		n++
	case 14:
		n++
	case 15:
		n++
	case 16:
		n++
	case 17:
		n++
	case 18:
		n++
	case 19:
		n++
	case 20:
		n++
	}
	if n > 100 {
		if n > 200 {
			if n > 300 {
				if n > 400 {
					n--
				}
			}
		}
	}
	if n > 100 {
		if n > 200 {
			if n > 300 {
				if n > 400 {
					n--
				}
			}
		}
	}
	if n > 100 {
		if n > 200 {
			if n > 300 {
				if n > 400 {
					n--
				}
			}
		}
	}
	return n
}
