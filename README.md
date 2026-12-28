# Linklet

A small link shortener that needs no account. One Go binary with the web page
built in, and a SQLite file.

**Early work:** it isn't finished, so expect changes. It listens on localhost by
default.

## Build and run

Needs Go 1.27 and Node.js 22.

    make
    ./linklet

Then open http://127.0.0.1:8090. To change settings, copy `config.example.toml`
to `config.toml`.

## Admin panel

Create an admin, then log in at `/admin`:

    ./linklet admin <username>

Run the same command again to set a new password, which also logs out all of
that admin's sessions. It works while the site is running.

Behind a reverse proxy, set `base_url` to the public `https://` address, so that
the login cookie is only sent over HTTPS. The proxy must add the visitor's
address to `X-Forwarded-For`, which Apache's `ProxyPass` does by itself.

## Blocklists

Once a day, Linklet downloads two lists from
[HaGeZi](https://github.com/hagezi/dns-blocklists): dangerous sites and other
link shorteners. Links are compared with them on your server, so nothing about
your links is sent anywhere. You can switch the lists off in the panel, and
block or allow domains of your own.

## Development

`make test` runs the tests. For front end work, keep `./linklet` running and use
`npm run dev` in `web/`.
