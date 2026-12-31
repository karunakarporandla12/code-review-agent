package scanner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanWithFileHandlerReturnsOnlyScannedFileContents(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		filepath.Join("src", "main.go"): "package sample\nfunc main() { println(\"ok\") }\n",
		"client.ts":                     "console.log('debug');\n",
		"README.md":                     "not a scanned source file\n",
		filepath.Join("node_modules", "dependency.js"): "console.log('ignored');\n",
	}
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	oversizedPath := filepath.Join(root, "large.go")
	if err := os.WriteFile(oversizedPath, make([]byte, 1024*1024+1), 0600); err != nil {
		t.Fatal(err)
	}

	saved := make(map[string]string)
	findings, count, err := ScanWithFileHandler(root, func(file ScannedFile) error {
		saved[file.Path] = string(file.Content)
		return nil
	})
	if err != nil {
		t.Fatalf("ScanWithFileHandler returned an error: %v", err)
	}
	if count != 2 || len(saved) != 2 {
		t.Fatalf("scanned %d files and saved %d, want 2", count, len(saved))
	}
	if got := saved[filepath.ToSlash(filepath.Join("src", "main.go"))]; got != files[filepath.Join("src", "main.go")] {
		t.Fatalf("saved Go source = %q, want %q", got, files[filepath.Join("src", "main.go")])
	}
	if got := saved["client.ts"]; got != files["client.ts"] {
		t.Fatalf("saved TypeScript source = %q, want %q", got, files["client.ts"])
	}
	if len(findings) != 1 || findings[0].FilePath != "client.ts" {
		t.Fatalf("findings = %#v, want the debug finding from client.ts", findings)
	}
}

func TestScanWithFileHandlerReturnsHandlerErrors(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package sample\n"), 0600); err != nil {
		t.Fatal(err)
	}

	_, _, err := ScanWithFileHandler(root, func(ScannedFile) error {
		return os.ErrPermission
	})
	if err == nil {
		t.Fatal("expected file handler error")
	}
}
