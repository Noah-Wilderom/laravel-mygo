package desktop_test

import (
	"io"
	"os"
	"strings"
	"testing"

	desktop "github.com/Noah-Wilderom/laravel-mygo"
	laravel "go.laravel.com"
	"go.laravel.com/console"
)

func TestInstallPreservesApplication(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("GOWORK", "off")
	for path, text := range map[string]string{"go.mod": "module example.org/shop\n\ngo 1.27\n", "main.go": "package main\n", "mygo.json": "{}"} {
		if err := os.WriteFile(path, []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	app, err := laravel.New(laravel.Options{Packages: []laravel.Package{desktop.Commands{}}})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	for range 2 {
		if err := app.Call(t.Context(), console.New(nil, io.Discard, io.Discard), "mygo:install"); err != nil {
			t.Fatal(err)
		}
	}
	for path, want := range map[string]string{"main.go": "package main\n", "mygo.json": "{}", "cmd/mygo/main.go": `"example.org/shop/bootstrap"`, "resources/ui/pages/welcome.go": "func Welcome(title string)"} {
		data, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(data), want) {
			t.Fatalf("%s: %q, %v", path, data, err)
		}
	}
}
