// Linklet is a small link shortener that needs no account.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata" // for TZ in the container, which has no such files

	"github.com/BurntSushi/toml"

	"linklet/internal/blocklist"
	"linklet/internal/clicks"
	"linklet/internal/server"
	"linklet/internal/store"
	"linklet/internal/web"
)

type config struct {
	Listen   string   `toml:"listen"`
	BaseURL  string   `toml:"base_url"`
	Database string   `toml:"database"`
	Proxies  []string `toml:"trusted_proxies"`
}

func loadConfig(path string, required bool) (config, error) {
	c := config{Listen: "127.0.0.1:8090", Database: "linklet.db", Proxies: []string{"127.0.0.1", "::1"}}
	md, err := toml.DecodeFile(path, &c)
	if errors.Is(err, fs.ErrNotExist) && !required {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if extra := md.Undecoded(); len(extra) > 0 {
		return c, fmt.Errorf("%s: unknown setting %q", path, extra[0].String())
	}
	return c, nil
}

// setTimeZone makes the program use the zone in TZ. Go does that by itself, but
// a library asks for the time while the program starts, before the built-in
// zones are there, and then it stays on UTC in the container.
func setTimeZone(tz string) error {
	tz = strings.TrimPrefix(tz, ":")
	if tz == "" || strings.HasPrefix(tz, "/") {
		return nil
	}
	zone, err := time.LoadLocation(tz)
	if err != nil {
		return fmt.Errorf("TZ is %q, which is not a time zone. Use a name like Europe/Paris", tz)
	}
	time.Local = zone
	return nil
}

func main() {
	path := flag.String("config", "config.toml", "configuration file")
	flag.Usage = func() {
		fmt.Fprint(flag.CommandLine.Output(), "Usage:\n"+
			"  linklet [-config file]                   run the site\n"+
			"  linklet [-config file] admin <username>  create an admin, or set a new password\n"+
			"  linklet version                          show the version\n")
	}
	flag.Parse()
	if err := setTimeZone(os.Getenv("TZ")); err != nil {
		log.Fatal(err)
	}
	if flag.NArg() == 1 && flag.Arg(0) == "version" {
		fmt.Println("Linklet", server.Version)
		return
	}
	required := false
	flag.Visit(func(f *flag.Flag) { required = required || f.Name == "config" })
	cfg, err := loadConfig(*path, required)
	switch args := flag.Args(); {
	case err != nil:
	case len(args) == 0:
		err = run(cfg)
	case len(args) == 2 && args[0] == "admin":
		err = setAdmin(cfg, args[1])
	default:
		flag.Usage()
		os.Exit(2)
	}
	if err != nil {
		log.Fatal(err)
	}
}

func run(cfg config) error {
	st, err := store.Open(cfg.Database)
	if err != nil {
		return err
	}
	defer st.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	lists, err := blocklist.New(ctx, st, blocklist.Sources)
	if err != nil {
		return err
	}
	counter := clicks.New(st)
	dist, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		return err
	}
	site, err := server.New(st, lists, counter, dist, cfg.BaseURL, cfg.Proxies)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: site, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 20 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute}
	var jobs sync.WaitGroup
	jobs.Go(func() { lists.Run(ctx) })
	jobs.Go(func() { counter.Run(ctx) })
	jobs.Go(func() { site.ExpireLinks(ctx) })
	defer func() { // before the database closes
		stop()
		jobs.Wait()
		if err := counter.Flush(context.Background()); err != nil {
			log.Printf("save clicks: %v", err)
		}
	}()
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	log.Printf("listening on http://%s", ln.Addr())
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}
	last, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(last)
}
