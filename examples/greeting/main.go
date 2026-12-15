package main

import (
	"log"
	"sync/atomic"

	desktop "github.com/Noah-Wilderom/laravel-mygo"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	app, err := laravel.New(options())
	if err != nil {
		return err
	}
	defer app.Close()
	return desktop.Run(app, "/", mygo.WindowOptions{Title: "Greeting", Width: 420, Height: 280})
}

type Greeting struct {
	Name string `json:"name"`
}

func (f *Greeting) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required, rule.Max(50)))
}

func options() laravel.Options {
	var message atomic.Value
	message.Store("Hello, world!")
	routes := desktop.Routes(func(route *routing.Router, _ *config.Config) {
		route.Get("/", func(r *web.Request) *web.Response {
			return desktop.Render(r, welcome, message.Load().(string))
		})
		route.Post("/greet", func(r *web.Request) *web.Response {
			form, err := r.Validate[Greeting]()
			if err != nil {
				return web.Fail(err)
			}
			message.Store("Hello, " + form.Name + "!")
			return web.NoContent()
		})
	})
	return laravel.Options{Packages: []laravel.Package{routes}}
}

func welcome(router *desktop.Router, message string) {
	name := router.Draft()
	submit := func() { router.Submit("POST", "/greet", Greeting{Name: name.Peek()}) }
	ui.Column().Style(s.Width(s.Fill), s.Padding(32), s.Gap(14)).Children(func() {
		ui.Text(message).Style(s.FontSize(22), s.FontWeight(s.Bold))
		ui.TextInput(name).Placeholder("Your name").OnSubmit(submit).Label("Name").Disabled(router.Busy)
		ui.PrimaryButton("Greet").OnClick(submit).Disabled(router.Busy)
		ui.Text(router.Message)
	})
}
