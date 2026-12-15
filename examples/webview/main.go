package main

import (
	"log"

	desktop "github.com/Noah-Wilderom/laravel-mygo"
	"github.com/egoist/mygo"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func main() {
	app, err := laravel.New(laravel.Options{Routes: laravel.Routes{Bare: routes}})
	if err != nil {
		log.Fatal(err)
	}
	defer app.Close()
	if err := desktop.RunWebView(app, "/", mygo.WindowOptions{Title: "Laravel WebView", Width: 500, Height: 300}); err != nil {
		log.Print(err)
	}
}

func routes(route *routing.Router, _ *config.Config) {
	route.Get("/", func(*web.Request) *web.Response {
		return web.HTML(`<!doctype html><meta charset="utf-8"><title>Laravel WebView</title>
<style>body{font:16px system-ui;margin:3rem;color:#272427}h1{font-size:28px}strong{color:#db372a}</style>
<h1>Hello from <strong>Laravel Go</strong></h1><p id="status">Loading…</p>
<script>fetch('/version').then(r=>r.json()).then(data=>{
  document.querySelector('#status').textContent = 'MyGo loaded Laravel ' + data.version + ' in a webview.'
})</script>`)
	})
	route.Get("/version", func(*web.Request) *web.Response {
		return web.JSON(map[string]string{"version": laravel.Version})
	})
}
