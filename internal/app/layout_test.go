package app

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const modulePath = "github.com/chaindead/telegram-mcp/internal/"

// The module boundaries hold: modules reach each other only over the event
// bus, and the kernel knows no module.
func TestModuleBoundaries(t *testing.T) {
	check := func(dir string, allowed func(imp string) bool) {
		t.Helper()
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: no files (%v)", dir, err)
		}
		for _, f := range files {
			af, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, is := range af.Imports {
				imp, _ := strconv.Unquote(is.Path.Value)
				if strings.HasPrefix(imp, modulePath) && !allowed(strings.TrimPrefix(imp, modulePath)) {
					t.Errorf("%s imports %s", f, imp)
				}
			}
		}
	}

	shared := func(imp string) bool {
		return imp == "kernel" || imp == "kernel/kerneltest" || imp == "contracts" || imp == "platform/eventbus"
	}
	modules, err := os.ReadDir("../modules")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range modules {
		check(filepath.Join("../modules", m.Name()), shared)
	}
	check("../kernel", func(imp string) bool { return imp == "contracts" || imp == "platform/eventbus" })
	check("../contracts", func(string) bool { return false })
	check("../platform/eventbus", func(string) bool { return false })
}
