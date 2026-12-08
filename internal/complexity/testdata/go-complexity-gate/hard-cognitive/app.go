package widgets

// Depth nests seven branches: cognitive 1+2+...+7 = 28, above the hard limit of 25.
func Depth(a, b, c, d, e, f, g bool) int {
	if a {
		if b {
			if c {
				if d {
					if e {
						if f {
							if g {
								return 7
							}
						}
					}
				}
			}
		}
	}
	return 0
}
