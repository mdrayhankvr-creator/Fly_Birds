// Command populate-showcase fills a school with one realistic, fictional
// school year, so every role's screens can be shown by clicking around.
//
// It is additive and idempotent: it keeps the school's identity, its public
// page, its administrators and anything else already there, adds only what a
// complete year is missing, and records every row it creates as showcase
// data (demo_records) so a later clean slate can tell it apart.
//
// A plan is read-only and reports exactly what a real run would add:
//
//	DATABASE_URL=... populate-showcase                 # plan only
//	DATABASE_URL=... populate-showcase -json           # plan as JSON
//
// A real run needs -confirm and a file to keep the one-time passwords in.
// They are never printed or logged; the file is encrypted with the
// passphrase in SHOWCASE_CREDENTIALS_PASSPHRASE (or typed at the prompt):
//
//	DATABASE_URL=... populate-showcase -confirm -credentials show-logins.enc
//
// The slips can be read back later with the same passphrase:
//
//	populate-showcase -read show-logins.enc
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/database"
	"github.com/mdrayhankvr-creator/Fly_Birds/backend/internal/showcase"
	"golang.org/x/term"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	f := flag.NewFlagSet("populate-showcase", flag.ContinueOnError)
	f.SetOutput(stderr)
	confirm := f.Bool("confirm", false, "make the changes; without it nothing is written and only the plan is reported")
	asJSON := f.Bool("json", false, "report as JSON")
	credentials := f.String("credentials", "", "file to write the one-time passwords to, encrypted; required with -confirm")
	read := f.String("read", "", "read back an encrypted credentials file and print the slips")
	perSection := f.Int("students-per-section", 28, "pupils to admit in each section, 25 to 30")
	if err := f.Parse(args); err != nil {
		return 2
	}
	if f.NArg() != 0 {
		fmt.Fprintln(stderr, "unexpected arguments")
		return 2
	}
	if *perSection < 25 || *perSection > 30 {
		fmt.Fprintln(stderr, "-students-per-section must be 25 to 30")
		return 2
	}
	if *read != "" {
		return readBack(*read, stdout, stderr)
	}
	if *confirm && *credentials == "" {
		fmt.Fprintln(stderr, "a real run needs -credentials <file>: the one-time passwords are written there and nowhere else")
		return 2
	}
	if *credentials != "" {
		if _, err := os.Stat(*credentials); err == nil {
			fmt.Fprintf(stderr, "%s already exists; choose a new file so passwords already handed out are not replaced\n", *credentials)
			return 2
		}
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		fmt.Fprintln(stderr, "set DATABASE_URL to a PostgreSQL connection string")
		return 2
	}
	passphrase := ""
	if *confirm {
		var err error
		if passphrase, err = passphraseFor(stderr); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
	}
	// A whole school year is a lot of rows, and every one of them goes
	// through the ordinary services: on a laptop a run takes tens of
	// minutes. It is one transaction, so a timeout costs nothing but time.
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Minute)
	defer cancel()
	db, err := database.Open(ctx, dsn)
	if err != nil {
		fmt.Fprintln(stderr, "database connection failed")
		return 1
	}
	sqlDB, err := db.DB()
	if err != nil {
		fmt.Fprintln(stderr, "database connection failed")
		return 1
	}
	defer sqlDB.Close()

	report, err := showcase.Run(ctx, db, showcase.Options{
		DryRun: !*confirm, Confirmed: *confirm, StudentsPerSection: *perSection,
	})
	if err != nil {
		fmt.Fprintln(stderr, "the showcase was not populated:", err)
		return 1
	}
	if *confirm && len(report.Credentials) > 0 {
		file := showcase.CredentialsFile{
			School: report.After.School, Session: report.Session, WrittenAt: time.Now().UTC(),
			Note:        "One-time passwords for the showcase logins. Each holder must choose their own password at the first sign-in; after the expiry an administrator must reset it.",
			Credentials: report.Credentials,
		}
		if err := showcase.WriteCredentials(*credentials, passphrase, file); err != nil {
			fmt.Fprintln(stderr, "the school was populated but the credentials file was not written:", err)
			return 1
		}
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			return 1
		}
		return 0
	}
	print(stdout, report, *credentials)
	return 0
}

// passphraseFor reads the passphrase from the environment, or asks for it.
// It is never echoed and never written anywhere but the encrypted file.
func passphraseFor(stderr io.Writer) (string, error) {
	if v := os.Getenv("SHOWCASE_CREDENTIALS_PASSPHRASE"); v != "" {
		return v, nil
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return "", fmt.Errorf("set SHOWCASE_CREDENTIALS_PASSPHRASE or run in an interactive terminal")
	}
	fmt.Fprint(stderr, "Passphrase for the credentials file: ")
	first, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(stderr)
	if err != nil {
		return "", err
	}
	fmt.Fprint(stderr, "Again: ")
	again, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(stderr)
	if err != nil {
		return "", err
	}
	if string(first) != string(again) {
		return "", fmt.Errorf("the two passphrases differ")
	}
	return string(first), nil
}

func readBack(path string, stdout, stderr io.Writer) int {
	passphrase := os.Getenv("SHOWCASE_CREDENTIALS_PASSPHRASE")
	if passphrase == "" {
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			fmt.Fprintln(stderr, "set SHOWCASE_CREDENTIALS_PASSPHRASE or run in an interactive terminal")
			return 2
		}
		fmt.Fprint(stderr, "Passphrase: ")
		raw, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(stderr)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		passphrase = string(raw)
	}
	file, err := showcase.ReadCredentials(path, passphrase)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "%s · session %s · written %s · %d logins\n\n",
		file.School, file.Session, file.WrittenAt.Format(time.RFC3339), len(file.Credentials))
	for _, c := range file.Credentials {
		where := c.Note
		if c.Class != "" {
			where = c.Class + " " + c.Section
		}
		fmt.Fprintf(stdout, "%-9s %-28s %-26s %-18s expires %s  %s\n",
			c.Role, c.Name, c.LoginID, c.Password, c.ExpiresAt.Format(time.DateOnly), where)
	}
	fmt.Fprintln(stdout, "\nEach holder must choose their own password at the first sign-in.")
	return 0
}

func print(w io.Writer, r showcase.Report, credentials string) {
	kind := "PLAN ONLY — nothing was written"
	if !r.DryRun {
		kind = "DONE"
	}
	fmt.Fprintf(w, "%s: %s, session %s\n", kind, r.After.School, r.Session)
	fmt.Fprintln(w, "\nWhat the school had, and has now:")
	rows := []struct {
		label         string
		before, after int
	}{
		{"classes", r.Before.Classes, r.After.Classes},
		{"sections", r.Before.Sections, r.After.Sections},
		{"subjects", r.Before.Subjects, r.After.Subjects},
		{"staff", r.Before.Staff, r.After.Staff},
		{"pupils", r.Before.Students, r.After.Students},
		{"guardians", r.Before.Guardians, r.After.Guardians},
		{"routine lessons", r.Before.Routines, r.After.Routines},
		{"combined lessons", r.Before.CohortsLive, r.After.CohortsLive},
		{"exams", r.Before.Exams, r.After.Exams},
		{"notices", r.Before.Notices, r.After.Notices},
		{"attendance records", r.Before.Attendance, r.After.Attendance},
		{"fee dues", r.Before.Fees, r.After.Fees},
		{"diary pages", r.Before.Diaries, r.After.Diaries},
		{"rooms", r.Before.Rooms, r.After.Rooms},
	}
	for _, row := range rows {
		fmt.Fprintf(w, "  %-20s %6d → %6d  (%+d)\n", row.label, row.before, row.after, row.after-row.before)
	}
	fmt.Fprintln(w, "\nRows this run creates, by kind:")
	for _, pair := range r.Counted() {
		fmt.Fprintf(w, "  %-26s %6d\n", pair[0], pair[1])
	}
	fmt.Fprintf(w, "\nClass routine: %d section lessons, %d combined lessons, %d planner issues, busiest teacher day %d periods\n",
		r.Routine.Lessons, r.Routine.Cohorts, r.Routine.Issues, r.Routine.BusiestLoad)
	if len(r.Notes) > 0 {
		fmt.Fprintln(w, "\nNotes:")
		for _, note := range r.Notes {
			fmt.Fprintln(w, "  -", note)
		}
	}
	if r.DryRun {
		fmt.Fprintln(w, "\nNothing was written: this was a plan. Add -confirm and -credentials <file> to make the changes.")
		return
	}
	if len(r.Credentials) == 0 {
		fmt.Fprintln(w, "\nNo login was created, so no credentials file was written: every account this needs already exists.")
		return
	}
	fmt.Fprintf(w, "\n%d logins were created; their one-time passwords are in %s and nowhere else.\n", len(r.Credentials), credentials)
	fmt.Fprintln(w, "Read them with: populate-showcase -read", credentials)
}
