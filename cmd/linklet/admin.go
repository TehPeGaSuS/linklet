package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"golang.org/x/term"

	"linklet/internal/password"
	"linklet/internal/store"
)

var usernameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,31}$`)

// setAdmin creates an admin or gives an existing one a new password.
func setAdmin(cfg config, username string) error {
	if !usernameRE.MatchString(username) {
		return errors.New("use up to 32 letters, numbers, dots, - and _ for the username")
	}
	pw, err := askPassword()
	if err != nil {
		return err
	}
	if err := password.Check(pw); err != nil {
		return err
	}
	st, err := store.Open(cfg.Database)
	if err != nil {
		return err
	}
	defer st.Close()
	created, err := st.SetAdmin(context.Background(), username, password.Hash(pw))
	if err != nil {
		return err
	}
	if created {
		fmt.Printf("Admin %s created. Log in at /admin.\n", username)
	} else {
		fmt.Printf("New password set for %s, and all their sessions were logged out.\n", username)
	}
	return nil
}

func askPassword() (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		// For scripts: one line on standard input.
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			return "", errors.New("no password on standard input")
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	var typed [2]string
	for i, prompt := range []string{"Password: ", "Repeat it: "} {
		fmt.Fprint(os.Stderr, prompt)
		b, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return "", err
		}
		typed[i] = string(b)
	}
	if typed[0] != typed[1] {
		return "", errors.New("the passwords are not the same")
	}
	return typed[0], nil
}
