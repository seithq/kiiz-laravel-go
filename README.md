# kiiz-laravel-go

Kiiz integration for [Laravel for Go](https://github.com/laravel/go-framework): a package that sets up an application to run on [Kiiz](https://kiiz.cloud). It starts with trusting Kiiz's load balancer.

## What it does

On Kiiz, requests reach your application through a load balancer that terminates TLS. The load balancer describes the original request in `X-Forwarded-*` headers. Laravel ignores those headers unless the request came from a proxy the application trusts. Without one:

- `r.IP()` returns the load balancer's address for every visitor, so per-IP rate limits are shared by everyone;
- `r.IsSecure()` is false, and the URLs your application generates start with `http://`.

On Laravel Cloud, the framework trusts the calling proxy automatically. This package does the same on Kiiz. When `KIIZ_CLOUD=true`, it sets the application's trusted proxies (`m.Proxies`) to `"*"`, or to the networks in `KIIZ_TRUSTED_PROXIES`. Anywhere else, such as on your machine or on another platform, it does nothing.

## Installing

Add the module:

```shell
go get github.com/seithq/kiiz-laravel-go
```

List the package in `bootstrap/app.go`:

```go
package bootstrap

import (
	kiiz "github.com/seithq/kiiz-laravel-go"
	laravel "go.laravel.com"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{kiiz.New()},
		// ...
	}
}
```

Your application's own `Middleware` option runs after every package's. If it sets `m.Proxies`, its list replaces the package's.

## Environment variables

| Variable | Default | Meaning |
| --- | --- | --- |
| `KIIZ_CLOUD` | `false` | Turns the package on. Kiiz sets `KIIZ_CLOUD=true` on every application it runs. When it is unset, the package registers nothing. |
| `KIIZ_TRUSTED_PROXIES` | `*` | Comma-separated IP addresses or CIDR networks to trust, such as `10.0.0.0/8, 192.0.2.0/24`. When it is empty, the package trusts `"*"`, meaning whichever proxy calls the application. A value that isn't an address or network stops the application from starting. |

To change the settings in code, pass a function to `New`. It runs after the package reads the environment:

```go
kiiz.New(func(cfg *kiiz.Config) {
	cfg.Proxies = []string{"10.0.0.0/8"}
})
```

Once the load balancer is trusted, the request's host comes from `X-Forwarded-Host`. In production, Laravel answers only the host in `APP_URL` and its subdomains, so set `APP_URL` to the application's public address.

Don't set `LARAVEL_CLOUD=true` on Kiiz to get the same effect. That flag also sends scheduled task output to a Laravel Cloud socket.

## What Kiiz's load balancer must do

The package only trusts the headers. They are correct only if the load balancer sets them as follows:

- **Overwrite `X-Forwarded-Proto` and `X-Forwarded-Host`**, never append to them. Laravel reads the first value of each, so if the load balancer appended its own value after one the visitor sent, the visitor's value would win.
- **Append the client's address to `X-Forwarded-For`.** With `"*"`, Laravel takes the visitor's address to be the last one in `X-Forwarded-For` that isn't the calling proxy's own, and ignores the addresses before it, since the visitor may have sent them.
- **When a CDN or another proxy sits in front of the load balancer, list every proxy's network in `KIIZ_TRUSTED_PROXIES`.** `"*"` skips only one hop, the proxy that calls the application, so behind a CDN `r.IP()` would be the CDN's address. With every proxy's network listed, Laravel skips them all and finds the visitor.

## Testing

```shell
go test ./...
```

## License

MIT. See [LICENSE](LICENSE).
