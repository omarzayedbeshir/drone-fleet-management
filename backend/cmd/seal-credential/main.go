package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/credentials"
)

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Getenv); err != nil {
		fmt.Fprintln(os.Stderr, "seal-credential:", err)
		os.Exit(1)
	}
}

func run(args []string, stdin io.Reader, stdout io.Writer, getenv func(string) string) error {
	flags := flag.NewFlagSet("seal-credential", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	newKey := flags.Bool("new-key", false, "print a new random encryption key")
	ref := flags.String("ref", "", "credential set, for example dji")
	name := flags.String("name", "", "credential name, for example api_key")
	if err := flags.Parse(args); err != nil {
		return errors.New("usage: seal-credential -new-key | seal-credential -ref dji -name api_key < secret")
	}
	if *newKey {
		key, err := credentials.NewKey()
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(stdout, "%s=%s\n", credentials.KeyEnv, key)
		return err
	}
	if *ref == "" || *name == "" {
		return errors.New("usage: seal-credential -new-key | seal-credential -ref dji -name api_key < secret")
	}
	if strings.ContainsAny(*ref+*name, "= \t") {
		return errors.New("reference and name must not contain spaces or '='")
	}
	key, err := credentials.ParseKey(getenv(credentials.KeyEnv))
	if err != nil {
		return fmt.Errorf("%s: %w", credentials.KeyEnv, err)
	}
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	secret := strings.TrimRight(line, "\r\n")
	if secret == "" {
		return errors.New("no secret on standard input")
	}
	sealed, err := key.Seal(*ref, *name, secret)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "AEROSYNC_%s_%s=%s\n", strings.ToUpper(*ref), strings.ToUpper(*name), sealed)
	return err
}
