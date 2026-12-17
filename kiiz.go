// Package kiiz configures a Laravel for Go application to run on Kiiz
// (https://kiiz.cloud).
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{kiiz.New()},
//
// On Kiiz, where KIIZ_CLOUD=true, the package makes the application trust
// Kiiz's load balancer, so r.IP() is the visitor's address and generated URLs
// use the scheme and host the visitor requested. Anywhere else it does
// nothing.
package kiiz

import (
	"slices"

	laravel "go.laravel.com"
)

// Config is the package's settings.
type Config struct {
	// Enabled turns the package on. KIIZ_CLOUD sets it, and it is off unless
	// set. Kiiz sets KIIZ_CLOUD=true on every application it runs.
	Enabled bool
	// Proxies lists the IP addresses and CIDR networks whose X-Forwarded-*
	// headers the application believes. KIIZ_TRUSTED_PROXIES sets them,
	// separated by commas. When it is empty, Proxies is ["*"]: the proxy that
	// calls the application, whatever its address. To change it in code,
	// assign a new list rather than appending, because "*" anywhere in the
	// list trusts every proxy. An empty list in code trusts no proxy.
	Proxies []string
}

// Kiiz runs an application on Kiiz. Install it with laravel.Options.Packages.
type Kiiz struct {
	configure []func(cfg *Config)
}

// New returns the package. Each configure function changes the settings that
// the package read from the environment.
func New(configure ...func(cfg *Config)) *Kiiz {
	return &Kiiz{configure: configure}
}

// Register installs the package in an application.
func (k *Kiiz) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		Enabled: env.Bool("KIIZ_CLOUD"),
		Proxies: env.List("KIIZ_TRUSTED_PROXIES"),
	}
	if len(cfg.Proxies) == 0 {
		cfg.Proxies = []string{"*"}
	}
	for _, change := range k.configure {
		change(&cfg)
	}

	if !cfg.Enabled {
		return nil
	}

	proxies := slices.Clone(cfg.Proxies)
	app.Middleware(func(m *laravel.Middleware) {
		m.Proxies = proxies
	})

	return nil
}
