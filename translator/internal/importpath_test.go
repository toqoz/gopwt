package internal

import (
	"go/build"
	"os"
	"path/filepath"
	"testing"
)

func TestHandleGlobalOrLocalImportPath(t *testing.T) {
	gopath := t.TempDir()
	wd := filepath.Join(gopath, "src", "github.com", "ToQoz", "gopwt", "translator", "internal")
	if err := os.MkdirAll(wd, 0755); err != nil {
		t.Fatal(err)
	}
	old := build.Default.GOPATH
	build.Default.GOPATH = gopath
	t.Cleanup(func() { build.Default.GOPATH = old })
	t.Chdir(wd)
	importPath, filepath, _ := HandleGlobalOrLocalImportPath(".")
	if importPath != "github.com/ToQoz/gopwt/translator/internal" {
		t.Errorf("expected=%#v, but got=%#v", "github.com/ToQoz/gopwt/translator/internal", importPath)
	}
	if filepath != wd {
		t.Errorf("expected=%#v, but got=%#v", filepath, wd)
	}

	importPath, filepath, _ = HandleGlobalOrLocalImportPath("")
	if importPath != "github.com/ToQoz/gopwt/translator/internal" {
		t.Errorf("expected=%#v, but got=%#v", "github.com/ToQoz/gopwt/translator/internal", importPath)
	}
	if filepath != wd {
		t.Errorf("expected=%#v, but got=%#v", wd, filepath)
	}

	importPath, filepath, _ = HandleGlobalOrLocalImportPath("github.com/ToQoz/gopwt/translator/internal")
	if importPath != "github.com/ToQoz/gopwt/translator/internal" {
		t.Errorf("expected=%#v, but got=%#v", "github.com/ToQoz/gopwt/translator/internal", importPath)
	}
	if filepath != wd {
		t.Errorf("expected=%#v, but got=%#v", wd, filepath)
	}
}
