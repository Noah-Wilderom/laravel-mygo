package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"
)

// Commands adds native development tools without changing Laravel's server or routes.
type Commands struct{}

func (Commands) Register(app *laravel.Registrar) error {
	app.Commands(command{"install", "Create a native window and welcome page"},
		command{"dev", "Run the native app and rebuild on changes"},
		command{"build", "Package the native app for this platform"})
	return nil
}

type command struct{ action, description string }

func (cmd command) Name() string        { return "mygo:" + cmd.action }
func (cmd command) Description() string { return cmd.description }
func (cmd command) Run(ctx context.Context, c *console.Console) error {
	if cmd.action != "install" {
		tool := exec.CommandContext(ctx, "go", "tool", "mygo", cmd.action)
		tool.Stdin, tool.Stdout, tool.Stderr = os.Stdin, os.Stdout, os.Stderr
		return tool.Run()
	}
	module, err := exec.CommandContext(ctx, "go", "list", "-f", "{{.Module.Path}}", ".").Output()
	if err != nil {
		return fmt.Errorf("run mygo:install at the application root: %w", err)
	}
	for _, file := range []struct{ path, content string }{
		{"mygo.json", manifest},
		{"cmd/mygo/main.go", fmt.Sprintf(entry, strings.TrimSpace(string(module))+"/bootstrap")},
		{"resources/ui/pages/welcome.go", welcome},
	} {
		if err := os.MkdirAll(filepath.Dir(file.path), 0755); err != nil {
			return err
		}
		f, err := os.OpenFile(file.path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if errors.Is(err, os.ErrExist) {
			c.Line("Keeping " + file.path)
			continue
		}
		if err != nil {
			return err
		}
		_, err = f.WriteString(file.content)
		if closeErr := f.Close(); err != nil || closeErr != nil {
			return errors.Join(err, closeErr)
		}
		c.Line("Created " + file.path)
	}
	c.Line(`In your GET / handler, return desktop.Render(pages.Welcome, "Welcome") for desktop.IsNative(r).`)
	return nil
}

const manifest = `{
  "name": "Laravel Go + MyGo",
  "slug": "laravel-mygo",
  "identifier": "com.example.laravelmygo",
  "main": "./cmd/mygo",
  "resourcesExclude": ["js/**", "css/**", "views/**", "ui/**"],
  "version": "0.1.0"
}
`

const entry = `package main

import (
	"log"

	desktop "github.com/Noah-Wilderom/laravel-mygo"

	%q
)

func main() {
	if err := desktop.Launch(bootstrap.Options()); err != nil {
		log.Fatal(err)
	}
}
`

const welcome = `package pages

import "github.com/egoist/mygo/ui"

func Welcome(title string) {
	ui.Text(title)
}
`
