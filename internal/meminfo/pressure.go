package meminfo

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// PressureFullAvg60 reads the avg60 field of the "full" line of the file at
// path (the shape of /proc/pressure/memory), in percent. A missing file, a
// missing line or field, or an unparsable value is an error.
func PressureFullAvg60(path string) (float64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 || fields[0] != "full" {
			continue
		}
		for _, field := range fields[1:] {
			val, ok := strings.CutPrefix(field, "avg60=")
			if !ok {
				continue
			}
			v, err := strconv.ParseFloat(val, 64)
			if err != nil {
				return 0, fmt.Errorf("parse full avg60 in %s: %w", path, err)
			}
			return v, nil
		}
		return 0, fmt.Errorf("no avg60 field on the full line in %s", path)
	}
	if err := sc.Err(); err != nil {
		return 0, err
	}
	return 0, fmt.Errorf("no full line in %s", path)
}
