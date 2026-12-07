package protocol

import (
	"reflect"
	"testing"
)

// TestShapeErrors pins the checker the question tests rely on: each shape error it reports, and
// the texts it lets through.
func TestShapeErrors(t *testing.T) {
	tests := []struct {
		name     string
		text     string
		commands []string
		want     []string
	}{
		{"plain text", "a\n\nb", nil, nil},
		{"leading blank lines skipped", "\n\n```\nx\n```\nafter", nil, []string{"the text starts with a code block"}},
		{"starts with a tilde fence", "~~~\nx\n~~~", nil, []string{"the text starts with a code block"}},
		{"fence later is fine", "a\n```\nx\n```", nil, nil},
		{"indented code", "a\n    code", nil, []string{"indented code block:     code"}},
		{"blank indented line is fine", "a\n    \nb", nil, nil},
		{"indent inside a fence is fine", "a\n```\n    code\n```", nil, nil},
		{"unclosed fence", "a\n```\nx", nil, []string{"a code block does not close"}},
		{"shorter closing fence does not close", "a\n````\nx\n```", nil, []string{"a code block does not close"}},
		{"longer closing fence closes", "a\n```\nx\n````", nil, nil},
		{"other character does not close", "a\n```\nx\n~~~", nil, []string{"a code block does not close"}},
		{"command as block", "a\n```bash\nls\n```", []string{"ls"}, nil},
		{"command in an indented block", "a\n  ```bash\n  ls\n  ```", []string{"ls"}, nil},
		{"line shorter than the indent", "a\n  ```\n \n  x\n  ```", []string{" \nx"}, nil},
		{"multi-line command", "a\n```\nl1\nl2\n```", []string{"l1\nl2"}, nil},
		{"command missing", "a\n```\nls\n```", []string{"pwd"}, []string{"command not as code block: pwd"}},
		{"command only as text", "a\nls", []string{"ls"}, []string{"command not as code block: ls"}},
		{"second command missing", "a\n```\nls\n```", []string{"ls", "pwd"}, []string{"command not as code block: pwd"}},
		{"errors in order", "```\nx\n```\n    code\n```\ny", []string{"zz"}, []string{
			"the text starts with a code block", "indented code block:     code",
			"a code block does not close", "command not as code block: zz"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := shapeErrors(tt.text, tt.commands...)
			if len(got) == 0 && len(tt.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("shapeErrors = %q, want %q", got, tt.want)
			}
		})
	}
}
