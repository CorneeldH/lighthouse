package scratch

import "testing"

func TestDir_RelativeHomeErrors(t *testing.T) {
	got, err := Dir(func(key string) string {
		if key == "HOME" {
			return "rel/home"
		}
		return ""
	})
	if err == nil {
		t.Errorf("Dir() = %q, want an error for a relative HOME", got)
	}
}
