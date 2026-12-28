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
	Listen   string `toml:"listen"`
	BaseURL  string `toml:"base_url"`
	Database string `toml:"database"`
}

func loadConfig(path string, required bool) (config, error) {
	c := config{Listen: "127.0.0.1:8090", Database: "linklet.db"}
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
	flag.Parse()
	required := false
	flag.Visit(func(f *flag.Flag) { required = required || f.Name == "config" })
	if err := run(*path, required); err != nil {
		log.Fatal(err)
	}
}

func run(path string, required bool) error {
	cfg, err := loadConfig(path, required)
	if err != nil {
		return err
	}
	st, err := store.Open(cfg.Database)
	if err != nil {
		return err
	}
	defer st.Close()
	dist, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		return err
	}
	handler, err := server.New(st, dist, cfg.BaseURL)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return err
	}
	if a, err := netip.ParseAddrPort(ln.Addr().String()); err == nil && !a.Addr().IsLoopback() {
		log.Print("warning: reachable from other machines, and there is no captcha or rate limit yet")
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
