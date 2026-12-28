# Linklet

A small link shortener that needs no account. One Go binary with the web page
built in, and a SQLite file.

**Early work:** there is no captcha, rate limit or admin panel yet, so don't put
it on the internet. It listens on localhost by default.

## Build and run

Needs Go 1.27 and Node.js 22.

    make
    ./linklet

Then open http://127.0.0.1:8090. To change settings, copy `config.example.toml`
to `config.toml`.

`make test` runs the tests. For front end work, keep `./linklet` running and use
`npm run dev` in `web/`.
