package importparse

import (
	"reflect"
	"testing"
)

func TestGoFileListsImportsWithLines(t *testing.T) {
	src := []byte("package a\n\nimport \"fmt\"\nimport (\n\t\"os\"\n)\n")
	got := GoFile("pkg/a.go", src)
	want := []Import{
		{File: "pkg/a.go", Line: 3, Path: "fmt"},
		{File: "pkg/a.go", Line: 5, Path: "os"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("GoFile = %v, want %v", got, want)
	}
}

func TestGoFileUnparsableIsEmpty(t *testing.T) {
	if got := GoFile("a.go", []byte("this is not go")); got != nil {
		t.Fatalf("GoFile = %v, want nil", got)
	}
}

func TestGoFileBlankAndAliasImports(t *testing.T) {
	src := []byte("package a\n\nimport (\n\t_ \"embed\"\n\tx \"example.com/m/x\"\n\t. \"strings\"\n)\n")
	got := GoFile("a.go", src)
	want := []Import{
		{File: "a.go", Line: 4, Path: "embed"},
		{File: "a.go", Line: 5, Path: "example.com/m/x"},
		{File: "a.go", Line: 6, Path: "strings"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("GoFile = %v, want %v", got, want)
	}
}
