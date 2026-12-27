package meminfo

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// PressureFullAvg60 reads the avg60 field of the "full" line of the file at
// path (the shape of /proc/pressure/memory), in percent.
func PressureFullAvg60(path string) (float64, error) {
	return PressureAvg60(path, "full")
}

// PressureAvg60 reads the avg60 field of the line named line ("some" or
// "full") of the file at path (the shape of /proc/pressure/*), in percent. A
// missing file, a missing line or field, or an unparsable value is an error.
func PressureAvg60(path, line string) (float64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 || fields[0] != line {
			continue
		}
		for _, field := range fields[1:] {
			val, ok := strings.CutPrefix(field, "avg60=")
			if !ok {
				continue
			}
			v, err := strconv.ParseFloat(val, 64)
			if err != nil {
				return 0, fmt.Errorf("parse %s avg60 in %s: %w", line, path, err)
			}
			return v, nil
		}
		return 0, fmt.Errorf("no avg60 field on the %s line in %s", line, path)
	}
	if err := sc.Err(); err != nil {
		return 0, err
	}
	return 0, fmt.Errorf("no %s line in %s", line, path)
}
