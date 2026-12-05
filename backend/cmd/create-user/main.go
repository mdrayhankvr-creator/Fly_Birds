// Command create-user adds one account to a school's database. It is how a
// new deployment gets its first administrator (see docs/DEPLOYMENT.md).
//
// The password is typed twice at an interactive prompt. Provisioning a school
// from a script has no terminal, so NEW_USER_PASSWORD supplies it instead,
// the same way seed-demo takes DEMO_PASSWORD. Only one of the two is ever
// used: when the variable is set nothing is prompted, and the password is
// never echoed or printed either way.
//
//	DATABASE_URL=... go run ./cmd/create-user -email head@school.example -role admin -name 'Full Name'
//	DATABASE_URL=... NEW_USER_PASSWORD=... go run ./cmd/create-user -email ... -must-change-password
package main

import (
	"context"
	"crypto/subtle"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/auth"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/database"
	"golang.org/x/term"
)

// passwordEnv carries the password when there is no terminal to type it at.
const passwordEnv = "NEW_USER_PASSWORD"

type options struct {
	email              string
	role               string
	name               string
	mustChangePassword bool
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	opts, code := parse(args, stderr)
	if code != 0 {
		return code
	}
	if os.Getenv("DATABASE_URL") == "" {
		fmt.Fprintln(stderr, "set DATABASE_URL to the school's PostgreSQL connection string")
		return 1
	}
	password, err := readPassword(stderr)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer wipe(password)
	// Hashing here rejects a too-short or invalid password before the command
	// opens the database, so a mistake changes nothing.
	hash, err := auth.HashPassword(string(password))
	if err != nil {
		if errors.Is(err, auth.ErrWeakPassword) {
			fmt.Fprintln(stderr, "the password must be 12 to 72 UTF-8 bytes; nothing was created")
			return 1
		}
		fmt.Fprintln(stderr, err)
		return 1
	}
	user, err := create(opts, hash)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if user.MustChangePassword {
		fmt.Fprintf(stdout, "Created %s user %s; they must choose a new password at the first sign-in\n", user.Role, user.Email)
		return 0
	}
	fmt.Fprintf(stdout, "Created %s user %s\n", user.Role, user.Email)
	return 0
}

func parse(args []string, stderr io.Writer) (options, int) {
	flags := flag.NewFlagSet("create-user", flag.ContinueOnError)
	flags.SetOutput(stderr)
	var opts options
	flags.StringVar(&opts.email, "email", "", "email address for the new user")
	flags.StringVar(&opts.role, "role", "admin", "one of the six Fly_Birds roles")
	flags.StringVar(&opts.name, "name", "", "display name, for example the person's full name (optional)")
	flags.BoolVar(&opts.mustChangePassword, "must-change-password", false, "make the account choose its own password at the first sign-in")
	if err := flags.Parse(args); err != nil {
		return opts, 2
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "unexpected argument %q\n", flags.Arg(0))
		return opts, 2
	}
	if opts.email == "" || !auth.ValidRole(opts.role) {
		fmt.Fprintln(stderr, "supply -email and a valid -role")
		return opts, 2
	}
	opts.name = strings.TrimSpace(opts.name)
	if !utf8.ValidString(opts.name) || len(opts.name) > 160 {
		fmt.Fprintln(stderr, "the name must be at most 160 characters")
		return opts, 2
	}
	return opts, 0
}

// readPassword takes the password from the environment when it is set, and
// otherwise asks for it twice without echoing. A script with neither is an
// error rather than a prompt nothing can answer.
func readPassword(stderr io.Writer) ([]byte, error) {
	if supplied, ok := os.LookupEnv(passwordEnv); ok {
		if supplied == "" {
			return nil, fmt.Errorf("%s is empty; unset it to be asked, or give the password", passwordEnv)
		}
		return []byte(supplied), nil
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return nil, fmt.Errorf("no terminal to type the password at; set %s instead", passwordEnv)
	}
	fmt.Fprint(stderr, "Password (12–72 UTF-8 bytes): ")
	first, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(stderr)
	if err != nil {
		return nil, err
	}
	// Asked twice: a typing mistake here would leave the school without a
	// usable administrator.
	fmt.Fprint(stderr, "Password again: ")
	again, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(stderr)
	if err != nil {
		wipe(first)
		return nil, err
	}
	same := subtle.ConstantTimeCompare(first, again) == 1
	wipe(again)
	if !same {
		wipe(first)
		return nil, fmt.Errorf("the two passwords differ; nothing was created")
	}
	return first, nil
}

func create(opts options, hash string) (*auth.User, error) {
	normalized, err := auth.NormalizeEmail(opts.email)
	if err != nil {
		return nil, fmt.Errorf("invalid email address")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, err := database.Open(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	defer sqlDB.Close()
	if err := database.Migrate(ctx, db); err != nil {
		return nil, err
	}
	user := &auth.User{
		Email:              normalized,
		PasswordHash:       hash,
		Role:               opts.role,
		IsActive:           true,
		DisplayName:        opts.name,
		MustChangePassword: opts.mustChangePassword,
	}
	if err := auth.NewRepository(db).CreateUser(ctx, user); err != nil {
		return nil, err
	}
	return user, nil
}

func wipe(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
