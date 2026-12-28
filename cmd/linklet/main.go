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
	"net/netip"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/BurntSushi/toml"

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

func main() {
	path := flag.String("config", "config.toml", "configuration file")
	flag.Usage = func() {
		fmt.Fprint(flag.CommandLine.Output(), "Usage:\n"+
			"  linklet [-config file]                   run the site\n"+
			"  linklet [-config file] admin <username>  create an admin, or set a new password\n")
	}
	flag.Parse()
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
	dist, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		return err
	}
	handler, err := server.New(st, dist, cfg.BaseURL, cfg.Proxies)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return err
	}
	if a, err := netip.ParseAddrPort(ln.Addr().String()); err == nil && !a.Addr().IsLoopback() {
		log.Print("warning: reachable from other machines, and there are no blocklists or reports yet")
	}
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 20 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	log.Printf("listening on http://%s", ln.Addr())
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(ctx)
}
