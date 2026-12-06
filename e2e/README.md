# Browser suites

End-to-end checks that drive a real headless Chrome or Edge over the Chrome
DevTools Protocol against a running Fly_Birds stack. They need Node 22 or
later and no npm packages.

| Script | What it checks |
|---|---|
| `suite.mjs` | Landing and login pages, every role's home dashboard and navigation, the attendance register flow, module screens, Bangla and English, mobile layout, dark theme, uncaught exceptions and Content-Security-Policy violations, guardian facilities in the student account, and the school landing page: identity, sign-in form on the page, no vendor marketing, demo quick sign-in only when the server offers it, the school shown once with no header sign-in link, a 375px phone layout, and the footer's one small "Powered by Fly_Birds" (118 checks). |
| `qa-sweep.mjs` | Every seeded role's live sidebar destinations at 1440px and 375px; fails on HTTP 4xx/5xx, JavaScript errors, raw translation keys, sign-in redirects, and page overflow. Set `QA_SWEEP_MATRIX=1` to check every page in EN/BN and light/dark for manual QA; default mode keeps CI runtime short. Writes `e2e/shots/qa-sweep/results.json`. |
| `whitelabel.mjs` | School branding: name, colours and logo applied across the shell, then restored (23 checks). |
| `exam-setup.mjs` | E5 exam setup: a term, a class blueprint built in the browser (class tests, components, combined papers, optional subjects, validation, worked sample), the term wizard, subject choices, component entry, provisional term results, who sees what, four screens in three sizes, both languages and themes, contrast and axe (83 checks). Run it after the suites that expect the seeded section sizes. |
| `result-publication.mjs` | E6 result versions: exam publication into versions, the publication centre, head-teacher approval and administrator publication in three clicks, what students and guardians see (no class-test detail), a correction through the exam page with superseded and verified versions, concurrent publication, grading-band and optional-subject changes after publication, withdrawal, withheld results, the annual result, permissions, four screens in three sizes, both languages and themes, contrast and axe (101 checks). It adds a term and a blueprint version to the demo student's class. |
| `daily-tasks.mjs` | Checkpoint 3's daily office tasks: the one-page admission (suggested roll, admission number and login, a guardian on record offered instead of copied, a refused admission leaving nothing behind, the slip and its one-time password that signs in), the fee counter (search by guardian phone and roll, dues oldest first, part, double-submitted and full payments, receipts with both names and the amount in words, keyboard use) and quick attendance on a phone (present by default, tap for absent and late, one Save, another device's mark kept); 375px for all three (55 checks). It records payments and today's attendance in an unmarked section, so run it after `suite.mjs` and `whitelabel.mjs`. |
| `diary-comments.mjs` | Student question and teacher reply in a seeded class diary, the teacher unread badge, the student's reply notification, EN/BN 375px threads and four screenshots. Run after `suite.mjs` and `daily-tasks.mjs` on a fresh seeded school. Set `E2E_SHOTS_DIR` for the screenshot folder. |
| `profiles-safety.mjs` | Student profile tabs, attendance, results with report-card links, and fees for the admin and student; staff sharing choices and photo; masked and audited NID reveal; mobile button targets; password reset, ended sessions, and forced change. It changes the demo teacher's profile and adds a throwaway user. Run after `suite.mjs`. |
| `profile-redesign.mjs` | Student and staff profile cover, stats, tabs, current subjects, attendance calendar, teacher access limits, approved-photo avatars (including live approval and child switcher), section labels in EN/BN, and 375px/1440px captures. Set `E2E_SHOTS_DIR` for eight screenshots and an index. Run after `profiles-safety.mjs` on fbqa-cp1b. |
| `checkpoint5.mjs` | Checkpoint 5: Create login on a student's profile with its bilingual slip, and signing in with the Student ID (any case) into the forced password change; the same answer for a wrong password and an unknown ID; logins for a whole section with one slip each, printed two across; bulk admission from CSV with per-row problems, no admit while a row has one, siblings sharing a guardian, Bangla names kept, logins created and a re-upload skipping everyone; the public school page below the sign-in form (sections, lightbox, public notices only, nothing personal, map link not embedded, Bangla, 375px); the slip's 14-day expiry date, the school details through `/school/settings`, and names for every phone top bar control in both languages; the public footer (school details without phone numbers, email link, Bangla at 375px, both themes with axe, links from another public page, empty details left out) (64 checks). The demo seed has its own gallery photos and public notice; this script opens its own photo by caption. It admits throwaway students and edits the public page, so run it last. |
| `public-design.mjs` | Public design styles and privacy: Modern Bold default, editor switch and persistence, uploaded-logo palette, reduced motion, private-field exclusion, 320/360/375px overflow, and axe in both languages and themes. Captures 24 full-page screenshots (three styles, two widths, two languages, two themes) in `E2E_SHOTS_DIR`, writes `index.md`, and restores the original page and logo. Run after the other suites on fbqa-cp1b. |
| `marks-workspace.mjs` | E4 teacher marks workspace: keyboard entry, autosave, conflicts, offline and recovery, paste, submission and review, access, three viewports, both languages and themes, contrast and axe, failing saves (49 checks). Prepare the school first with `marks-workspace-setup.mjs`, which adds students to the demo sections, so run the other suites before it; see docs/exams/E4_MARKS_WORKSPACE.md §8. |
| `promotion-ui.mjs` | M15 year-end promotion screens: who sees them (administrator and head teacher only), class progression set on its screen, a batch from the create form, an override with a reason, head-teacher approval, apply through the confirmation, revert refused after activity in the new year with the reason shown, then reverted, the concession review, eight screens at 1440px and 375px in both languages and themes, contrast and axe (34 checks). It adds a session, a class and a fee category to the demo school. |
| `result-documents.mjs` | E7 result documents: a realistic class (60 students, nine subjects with CQ/MCQ/practical, a fourth subject, class tests) published through the API; the head teacher's provisional preview, students' own marksheets in English and Bangla, class documents for the administrator and the class's teacher (the 60-student bundle in the background with progress), who may not have what, the public QR check without personal data, a correction making new documents, blueprint presets and copying another class, five screens at 1440px and 375px in both languages and themes, contrast and axe (31 checks). Sample PDFs go to `E7_SAMPLES`; it reads one QR token from the database container (`E2E_DB_CONTAINER`, default `m15b1-db-1`). Run it on a freshly seeded school after `suite.mjs`. |
| `lifecycle-audit.mjs` | Lifecycle audit fixes: a classmate withdrawn has the later unpaid months cancelled (the month they left kept), seen on the Dues tab by the accountant and reverted with a reason by the administrator; a counter payment reversed from its receipt as a refund (dues owed again, receipt marked Reversed, ledger nets to zero, once, administrator only); a late fine set in Fee setup charged once to a later overdue due and shown at the counter; Friday as the default weekly off day and a published holiday refusing new attendance with the reason shown while recorded attendance stays; four screens at 1440px and 375px in both languages and themes, contrast and axe. Run it after `suite.mjs` and `daily-tasks.mjs`. |
| `exam-routine.mjs` | E8 term exam routine planner: rooms, a term's routine started in the browser, a Friday and a class clash refused with their rule, the generated draft (no hard conflict, hand-placed paper kept, the same draft twice), submission, the head teacher's approval (and no planning buttons), publication with its content hash, the student's next exam and own room, the teacher's duties, class, room, invigilation and student PDFs in English and Bangla (saved to `E2E_PDF_DIR`), an amendment with its difference and the moved paper marked for students; five screens at 1440px and 375px in both languages and themes, contrast and axe. It leaves a published routine; run it on a freshly seeded school after `suite.mjs`. |
| `class-routine-planner.mjs` | Class planner preview, 45-minute lunch, manual placement and overlap warning, draft persistence, confirmation cancellation and publication, plus 375px overflow. It creates a room and publishes a routine. The script refuses any URL except `http://127.0.0.1:15173`; use a newly created disposable demo database and a local-only backend and Vite server. Set `ROUTINE_PLANNER_E2E_BASE_URL` and `DEMO_PASSWORD`. Never point it at an existing school. |
| `teacher-bulk-setup.mjs` | Admin-only TEST teacher preview, confirmation cancellation, encrypted one-time export, retry without passwords, forced first-login password change, teacher-role denial and 375px layout. Run only with `node e2e/teacher-bulk-setup-local.mjs`; its dedicated local database and ports keep it away from existing schools. |

| `marksheet-admit.mjs` | Marksheet v2 and admit cards: the class teacher assigned on the Sections page, a teacher's signature (upload refused when broken) shown on their profile, class teacher comments (a preset and own words) and the head teacher's review, a term with combined Bangla papers published, the student's marksheet in English and Bangla (one page each, photo, parents), a failed student's with a long comment, a changed comment making a new document while the result stays, the old report card offering the PDF, the term's routine published, admit cards by the class teacher (own section only), for a whole class (two per page) and the student's own, the fee hold with an unpaid exam fee, the student told why, the accountant's release in the browser; five screens at 1440px and 375px in both languages and themes, contrast and axe. Samples go to `E2E_PDF_DIR`. It adds subjects, a term, results, a routine and a fee, and restores the admit card settings; run it on a freshly seeded school after `suite.mjs`. |
| `marksheet-plain-exam.mjs` | A marksheet for an exam run the simple way: subjects marked out of their full marks, no component breakdown and no blueprint, which is what Exams → create an exam gives and what leaves the published result with no component columns. Creates the exam, enters marks for the section, publishes, downloads the staff marksheet in English and Bangla as one-page PDFs, checks the student's published version, locks the exam and downloads again, and does a second student (10 checks). It leaves one locked exam on the school; run it after `suite.mjs`. PDFs go to `E2E_PDF_DIR`. |
| `password-reset.mjs` | "Forgot password" end to end against a fake SMTP relay the script runs itself: the sign-in page offering the link (and still naming the school office), the form answering the same way for an address with and without an account, the bilingual message and the link in it, the new-password form with mismatched entries refused, the password set and an administrator's forced change cleared, the link dead on second use, an unissued link answering the same error, the Bangla pages at 375px, and the availability check not being rate limited (30 checks). Its relay is `smtp-sink.mjs`, shared with `gmail-recovery.mjs`. The stack must point `SMTP_HOST`/`SMTP_PORT` at this process with `SMTP_SECURITY=none`, as `deploy/m15b1.env` does. It creates and then suspends one throwaway user and touches no demo account. |
| `gmail-recovery.mjs` | A recovery email added, confirmed and used, against the same fake relay: a student login made from an unused roster student, the address refused with a wrong current password, accepted with the right one, the confirmation message with its link, its 6-digit code and its expiry, nothing sent while the address is unconfirmed, the link confirming it while signed out and showing the mailbox name hidden, the link dead on second use, "Forgot password" by **Student ID** sending the reset link to the confirmed address only, the password set, the "password was changed" notice, the old password refused and the new one working, then the code fallback on a changed address, the notice to the address it replaced, Bangla and 375px, and an administrator seeing the address, clearing it and nothing being sent afterwards (57 checks). Same `SMTP_` requirement as `password-reset.mjs`; `SMTP_SINK_PORT` moves the relay. It creates and then suspends one throwaway student login and touches no demo account. |
| `refresh-race.mjs` | A navigation that lands while the app is refreshing its token must not sign the person out: a refresh started and then caught by a navigation, then the same thing deterministically — the server rotates the pair and the browser is put back to the superseded one, which must still sign the person in — and then the proof that it works only once, a second presentation of the same pair ending the session as a copied token must, before signing in again (12 checks). It reads and restores this browser's own auth cookies over CDP; it signs the demo administrator in and out and leaves no data behind. |
| `narrow-phones.mjs` | No page scrolls sideways on a narrow phone: signed out and as every demo role, every page reachable from the menu and from links (one per route pattern), every tab and the open phone menu, in English and Bangla. A page fails when the document is wider than the screen or anything sticks out past the right edge without a scrolling parent. 360px by default; `WIDTHS=320,360,375`, `LANGS=en` and `ROLES=admin,teacher` change the run (15 checks by default). It only reads pages; CI runs it. |
| `ux-round2.mjs` | UX round 2: a logo uploaded in School settings (served resized, transparency kept, on the public pages); a student's own photo cropped in the browser and sent, the class teacher's rejection with a reason the student sees, a new photo approved by the administrator and becoming the student's photo, the photo in use unchanged until then; the photo setting turned off; ten compact login slips printed on two A4 pages, each within its 67 mm cell (20 checks). It makes demo.teacher the class teacher of the student's section and uploads a logo, both put back at the end, and creates one student login. |

## Requirements

For the class planner on this Windows development machine, run `node e2e/class-routine-planner-local.mjs` from the repository root. The runner verifies that `m15-testdb` is bound only to `127.0.0.1:55415`, creates a uniquely named database and temporary login, starts the API and Vite on dedicated local ports, runs the browser checks, stops those processes and disables the test login. It leaves the disposable database for inspection and does not use an existing school database.

- A stack whose database holds a **freshly seeded demo school** (the suite
  expects today's attendance register to be empty). Never point the suites at
  a real school.
- `DEMO_PASSWORD`: the password given to `seed-demo`.

```sh
# Production-style stack on http://localhost:8081 (see docs/DEPLOYMENT.md)
docker compose --env-file deploy/<qa>.env -f deploy/compose.prod.yaml exec -T -e DEMO_PASSWORD backend /app/seed-demo -confirm

DEMO_PASSWORD='...' E2E_BASE_URL=http://localhost:8081 node e2e/suite.mjs
DEMO_PASSWORD='...' E2E_BASE_URL=http://localhost:8081 node e2e/whitelabel.mjs
```

## Demo quick sign-in (local testing only)

The API can offer one-click sign-in for the five seed-demo staff and student
accounts, for the owner's local testing. It is off unless the API starts with
`DEMO_QUICK_LOGIN=true`; `deploy/compose.prod.yaml` never passes that variable
and school provisioning never sets it. Turn it on for a disposable stack with
an override file kept outside the repository:

```yaml
# quick-login.override.yaml
services:
  backend:
    environment:
      DEMO_QUICK_LOGIN: "true"
```

```sh
docker compose -p <qa> --env-file <qa>.env -f deploy/compose.prod.yaml -f quick-login.override.yaml up -d
```

The server signs in only accounts that seed-demo recorded in `demo_records`
at the demo address, only for requests addressed to `localhost` or a loopback
address from a page on such an origin, and audit-logs each sign-in as
`auth.demo_quick_login`. No password reaches the browser.

## Environment variables

| Variable | Default | Purpose |
|---|---|---|
| `E2E_BASE_URL` | `http://127.0.0.1:5173` | Address of the web app. |
| `DEMO_PASSWORD` | (required) | Demo account password. |
| `E2E_BROWSER` | auto-detected | Path to a Chrome or Edge executable. |
| `E2E_INSECURE_TLS` | unset | `1` accepts a self-signed certificate (local HTTPS only). |
| `E2E_BROWSER_TIMEOUT_MS` | `30000` | How long one browser start may take to become ready. |
| `E2E_BROWSER_ATTEMPTS` | `2` | Browser starts to try before the script stops. |
| `E2E_CDP_TIMEOUT_MS` | `45000` | How long one DevTools command may take to answer. |

## Browser startup

`cdp.mjs` starts a private browser for each `launch()` and connects only to
that browser:

- **Port.** The browser picks a free DevTools port and records it in its own
  throwaway profile (`DevToolsActivePort`). The `port` that scripts pass is
  accepted but unused, so a leftover browser or another program on a fixed
  port can never answer instead.
- **Readiness and errors.** Readiness is polled up to `E2E_BROWSER_TIMEOUT_MS`.
  A browser that cannot be started, exits during startup or never becomes
  ready fails that attempt at once, with the last lines of its own error
  output. One failed start is retried; if every attempt fails, the script
  stops with an error and runs no checks.
- **Lost connection.** If the browser exits or its connection drops during a
  run, pending and later commands fail with "browser connection closed"
  instead of hanging.
- **A page that stops answering.** A renderer can stop answering DevTools
  with nothing to say about it — it happens on a machine short of memory —
  and a command that is never answered would hold up the whole run. Every
  command gives up after `E2E_CDP_TIMEOUT_MS` with "the page stopped
  responding", and `waitFor` passes that on rather than taking it for a page
  that is still loading.
- **Browser dialogs.** A native `confirm()`, or the prompt a page raises over
  unsaved work, freezes the renderer until somebody answers it. The harness
  answers such a dialog and keeps what it said in `b.dialogs`, which a test
  can assert on.
- **Cleanup.** Only the browser process this run started is stopped (on
  `close()`, on a failed start, or when the script exits), and its profile is
  deleted. `E2E_BROWSER` must point to an existing file; a wrong path is an
  error, not a silent fallback to another browser.

`node --test e2e/cdp.test.mjs` checks this behaviour. Most cases use
`testdata/fake-browser.mjs`, a stand-in that can start slowly, crash, hang,
drop its connection or take a command and never answer it; the cases that
need a real browser start one three times while another program holds the old
fixed port, sign in against a slow disposable server, and let a page raise a
dialog.

Screenshots and `suite.json` results are written to `e2e/shots/`, which Git
ignores. Each script exits non-zero when any check fails.
