package kiiz_test

import (
	"slices"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	kiiz "github.com/seithq/kiiz-laravel-go"
)

// seen is what the test application's /whoami route reports about a request.
type seen struct {
	IP     string `json:"ip"`
	Secure bool   `json:"secure"`
	URL    string `json:"url"`
}

// newApp builds a test application with the package installed and a /whoami
// route. Test requests come from 192.0.2.1 unless a test calls WithIP.
func newApp(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	// Pin the package's settings, and Laravel Cloud's, so a variable in the
	// process environment can't change the results.
	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"KIIZ":                 "", // v0.1.0's flag, which the package no longer reads
			"KIIZ_CLOUD":           "",
			"KIIZ_TRUSTED_PROXIES": "",
			"LARAVEL_CLOUD":        "",
		}),
	}, with...)

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{kiiz.New()},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/whoami", func(r *web.Request) *web.Response {
					link, err := urls.Route(r, "whoami")
					if err != nil {
						return web.Abort(500)
					}

					return web.JSON(seen{IP: r.IP(), Secure: r.IsSecure(), URL: link})
				}).Name("whoami")
			},
		},
	}, with...)
}

func onKiiz(vars ...string) laraveltest.Option {
	env := map[string]string{"KIIZ_CLOUD": "true"}
	for pair := range slices.Chunk(vars, 2) {
		env[pair[0]] = pair[1]
	}

	return laraveltest.Env(env)
}

func whoami(client *laraveltest.Client) seen {
	return client.Get("/whoami").AssertOK().JSON[seen]()
}

// forwarded returns client sending the headers a load balancer adds for a
// visitor at 203.0.113.7 who requested https://shop.example.org.
func forwarded(client *laraveltest.Client) *laraveltest.Client {
	return client.
		WithHeader("X-Forwarded-For", "203.0.113.7").
		WithHeader("X-Forwarded-Proto", "https").
		WithHeader("X-Forwarded-Host", "shop.example.org")
}

func TestOnKiizForwardedProtoMakesGeneratedURLsSecure(t *testing.T) {
	client := newApp(t, onKiiz())

	got := whoami(client.WithHeader("X-Forwarded-Proto", "https"))

	if !got.Secure {
		t.Errorf("r.IsSecure() = false, want true")
	}
	if !strings.HasPrefix(got.URL, "https://") {
		t.Errorf("urls.Route = %q, want an https:// URL", got.URL)
	}
}

func TestOnKiizForwardedHostIsTheGeneratedURLsHost(t *testing.T) {
	client := newApp(t, onKiiz())

	got := whoami(forwarded(client))

	if got.URL != "https://shop.example.org/whoami" {
		t.Errorf("urls.Route = %q, want https://shop.example.org/whoami", got.URL)
	}
}

func TestOnKiizForwardedForIsTheVisitorsIP(t *testing.T) {
	client := newApp(t, onKiiz())

	got := whoami(client.WithHeader("X-Forwarded-For", "203.0.113.7"))

	if got.IP != "203.0.113.7" {
		t.Errorf("r.IP() = %q, want 203.0.113.7", got.IP)
	}
}

func TestOffKiizForwardedHeadersAreIgnored(t *testing.T) {
	for name, option := range map[string]laraveltest.Option{
		"KIIZ_CLOUD unset":       laraveltest.Env(nil),
		"KIIZ_CLOUD=false":       laraveltest.Env(map[string]string{"KIIZ_CLOUD": "false"}),
		"only the old KIIZ=true": laraveltest.Env(map[string]string{"KIIZ": "true"}),
	} {
		t.Run(name, func(t *testing.T) {
			client := newApp(t, option)

			got := whoami(forwarded(client))

			if got.IP != "192.0.2.1" {
				t.Errorf("r.IP() = %q, want the peer, 192.0.2.1", got.IP)
			}
			if got.Secure {
				t.Errorf("r.IsSecure() = true, want false")
			}
			if strings.HasPrefix(got.URL, "https://") || strings.Contains(got.URL, "shop.example.org") {
				t.Errorf("urls.Route = %q, want an http:// URL for the request's own host", got.URL)
			}
		})
	}
}

func TestTrustedProxiesReplaceStar(t *testing.T) {
	t.Run("an untrusted peer's headers are ignored", func(t *testing.T) {
		client := newApp(t, onKiiz("KIIZ_TRUSTED_PROXIES", "10.0.0.0/8"))

		got := whoami(forwarded(client))

		if got.IP != "192.0.2.1" || got.Secure {
			t.Errorf("got %+v, want the headers from 192.0.2.1 ignored", got)
		}
	})

	t.Run("a trusted peer's headers are believed", func(t *testing.T) {
		client := newApp(t, onKiiz("KIIZ_TRUSTED_PROXIES", "10.0.0.0/8"))

		got := whoami(forwarded(client.WithIP("10.1.2.3")))

		if got.IP != "203.0.113.7" || !got.Secure {
			t.Errorf("got %+v, want the visitor 203.0.113.7 over https", got)
		}
	})

	t.Run("every listed proxy is skipped", func(t *testing.T) {
		// A CDN at 192.0.2.50 in front of the load balancer at 192.0.2.1.
		// "*" skips only the load balancer and would report the CDN.
		client := newApp(t, onKiiz("KIIZ_TRUSTED_PROXIES", "192.0.2.0/24, 10.0.0.0/8"))

		got := whoami(client.WithHeader("X-Forwarded-For", "203.0.113.7, 192.0.2.50"))

		if got.IP != "203.0.113.7" {
			t.Errorf("r.IP() = %q, want the visitor, 203.0.113.7", got.IP)
		}
	})
}

func TestStarSkipsOnlyTheCallingProxy(t *testing.T) {
	client := newApp(t, onKiiz())

	got := whoami(client.WithHeader("X-Forwarded-For", "203.0.113.7, 192.0.2.50"))

	if got.IP != "192.0.2.50" {
		t.Errorf("r.IP() = %q, want 192.0.2.50, the last address before the calling proxy", got.IP)
	}
}

func TestAnApplicationsMiddlewareOptionOverridesThePackage(t *testing.T) {
	var before []string
	client := newApp(t, onKiiz(), laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Middleware = func(m *laravel.Middleware, _ *config.Config) {
			before = slices.Clone(m.Proxies)
			m.Proxies = nil
		}
	}))

	if !slices.Equal(before, []string{"*"}) {
		t.Errorf("m.Proxies before the application's Middleware option = %q, want [*]", before)
	}

	got := whoami(forwarded(client))

	if got.IP != "192.0.2.1" || got.Secure {
		t.Errorf("got %+v, want the headers ignored once the application clears m.Proxies", got)
	}
}

func TestConfigureFunctionsChangeTheSettings(t *testing.T) {
	install := func(configure ...func(cfg *kiiz.Config)) laraveltest.Option {
		return laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
			options.Packages = []laravel.Package{kiiz.New(configure...)}
		})
	}

	t.Run("Enabled turns the package on without KIIZ_CLOUD", func(t *testing.T) {
		client := newApp(t, install(func(cfg *kiiz.Config) {
			cfg.Enabled = true
		}))

		got := whoami(client.WithHeader("X-Forwarded-For", "203.0.113.7"))

		if got.IP != "203.0.113.7" {
			t.Errorf("r.IP() = %q, want 203.0.113.7", got.IP)
		}
	})

	t.Run("Proxies replaces the list read from the environment", func(t *testing.T) {
		client := newApp(t, onKiiz(), install(func(cfg *kiiz.Config) {
			cfg.Proxies = []string{"10.0.0.0/8"}
		}))

		got := whoami(forwarded(client))

		if got.IP != "192.0.2.1" || got.Secure {
			t.Errorf("got %+v, want the headers from 192.0.2.1 ignored", got)
		}
	})

	t.Run("no Proxies trusts no proxy", func(t *testing.T) {
		client := newApp(t, onKiiz(), install(func(cfg *kiiz.Config) {
			cfg.Proxies = nil
		}))

		got := whoami(forwarded(client))

		if got.IP != "192.0.2.1" || got.Secure {
			t.Errorf("got %+v, want the headers from 192.0.2.1 ignored", got)
		}
	})
}

func TestAnInvalidTrustedProxyStopsTheApplication(t *testing.T) {
	_, err := laravel.New(laravel.Options{
		Config: laraveltest.Config(),
		Env: config.NewEnv(map[string]string{
			"KIIZ_CLOUD":           "true",
			"KIIZ_TRUSTED_PROXIES": "10.0.0.0/8, not-an-address",
		}),
		Packages: []laravel.Package{kiiz.New()},
	})

	if err == nil || !strings.Contains(err.Error(), "not-an-address") {
		t.Fatalf("got %v, want an error naming not-an-address", err)
	}
}
