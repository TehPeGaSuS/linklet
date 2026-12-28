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

## Run it on a server

You need Docker with the compose plugin, and a web server for HTTPS. The
site is at `127.0.0.1:8090` only, so nobody reaches it from outside
except through your web server.

1. Get the files and make a folder for the settings and the database:

       git clone https://github.com/TehPeGaSuS/linklet.git
       cd linklet
       mkdir data
       cp deploy/config.toml data/config.toml

2. In `data/config.toml`, set `base_url` to your address, like
   `"https://example.com"`.
3. The container runs as user 1000. If `id -u` says something else, change
   `user` in `compose.yaml`. With rootless Docker, use `"0:0"`, which is your own
   user there. Set your time zone too, it decides when a day starts in the
   click numbers.
4. Build and start it, then create your admin:

       docker compose up -d --build
       docker compose exec linklet /linklet admin <username>

5. Point your web server at it. For Apache, start with
   [deploy/apache.conf](deploy/apache.conf).

`docker compose logs -f` shows what it is doing.

**Backup:** everything is in `data/linklet.db`. This is safe while the site is
running, but copying the file is not:

    sqlite3 data/linklet.db ".backup linklet-backup.db"

**Update:** make a backup, run `git pull`, then
`docker compose up -d --build` again. The database is upgraded by itself, and an
older version can't open it afterwards.

## Admin panel

Create an admin, then log in at `/admin`:

    ./linklet admin <username>

In the container, that is `docker compose exec linklet /linklet admin <username>`.

Run the same command again to set a new password, which also logs out all of
that admin's sessions. It works while the site is running.

Behind a reverse proxy, set `base_url` to the public `https://` address, so that
the login cookie is only sent over HTTPS. The proxy must add the visitor's
address to `X-Forwarded-For`, which Apache's `ProxyPass` does by itself.

## API

Programs can make links too. Open `/api` on your site to see how. Without a key
there is a small daily limit, which you can change in the settings. Keys for
your own bots are made in the panel, under API keys.

## Privacy

`/privacy` tells visitors what Linklet keeps. If your site is behind Cloudflare,
tick that in the settings, so that the page says so. It doesn't know what your web
server writes to its own log, so check that yourself.

## Blocklists

Once a day, Linklet downloads two lists from
[HaGeZi](https://github.com/hagezi/dns-blocklists): dangerous sites and other
link shorteners. Links are compared with them on your server, so nothing about
your links is sent anywhere. You can switch the lists off in the panel, and
block or allow domains of your own.

## Development

`make test` runs the tests. For front end work, keep `./linklet` running and use
`npm run dev` in `web/`.

## Licence

Copyright (C) 2026 TehPeGaSuS

Linklet is free software under the
[GNU Affero General Public License, version 3](LICENSE) only. If you run a
changed version that others can use, you must offer them its source code. The
"Source code" link on the front page is for that, see `SOURCE` in
`web/src/main.jsx`.

The fonts, Anybody and Atkinson Hyperlegible Next, are under the SIL Open Font
License 1.1. Other parts that are built in keep their own licences.
