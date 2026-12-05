# A whole school year, start to finish — 2026-12-05

Branch `feature/full-school-test`, from `origin/main` at `0576f37`.

## What was built

`e2e/full-school.mjs` walks one school year on a stack that starts with
nothing but two administrators and an empty database: 21 phases, 191 checks,
about eight minutes. `e2e/full-school-slate.mjs` makes that clean slate (it
recreates the database of the QA stack and creates the two administrators,
each having to choose their own password at the first sign-in).

The year: the two administrators sign in and change their passwords; school
settings, logo and the public page; the modules the school uses, switched on;
session, classes six to ten, sections A and B, fourteen subjects with their
national codes, groups and two fourth subjects in nine and ten, every
student's religion course; head teacher, fourteen subject teachers and an
accountant, each with a first password to replace; subject assignments and a
class teacher for every section; one student admitted at the counter with a
photograph, thirty-four more from a spreadsheet including a sibling pair on
one phone; sign-in slips; the weekly routine (lunch and clash refusals, then
94 lessons published); the register; the class diary with homework handed in,
a question from home and the teacher's reply, and the notifications that
follow; a notice, published to the school and to the public page; fees raised
for a class, paid at the counter, receipted, and refused when overpaid; the
half-yearly examination with CQ, MCQ and practical components and a class
test worth 20; the examination routine approved by the head teacher and
published, and the admit cards; marks entered by the subject teacher,
returned with a reason, put right and approved; the class teacher's comments
and the head teacher's review; the publication centre; transcripts in English
and Bangla, the tabulation sheet and the merit list; a correction after
publication, which makes a second version and closes the first; a plain
examination with no components at all; next year's promotion as a preview
only; a backup, verified and downloaded. The last phase opens every page of
every role at 375 px and 1440 px in English and Bangla — 376 page visits —
and fails on a 4xx/5xx, a JavaScript or console error, an untranslated key or
a page that scrolls sideways.

## Bugs found and fixed

- **The examination routine would not print at all.** A routine with no
  holidays, no instructions and no amendment reason gave the renderer a JSON
  null where its list of notes belongs; the template asks that list for its
  length, which Typst cannot do to nothing. Every routine PDF of such a term
  — class, room and invigilation, both languages — answered 500. The demo
  schools always had instructions or a holiday, so this only shows on a
  school whose first examination carries neither. Fixed in
  `backend/internal/documents/routine.go`; the test walks the whole document
  data and names anything handed to the renderer as nothing.
- **Two staff actions read as one label.** "Create staff with login" and
  "Synthetic teacher bulk setup" sat as inline controls in a vertically
  spaced column, so nothing separated them and the page read "Create staff
  with loginSynthetic teacher bulk setup". Now a wrapping row with a gap.
- **The next admission number was not the same twice.** After a bulk import
  the counter suggested a number or nothing depending on which rows came back
  first, because rows written in one transaction share a `created_at` and the
  tie was broken on the random id. Fixed earlier on this branch.
- **A refused fourth-subject rule did not say why.** Blueprint refusals that
  name what to put right now reach the administrator instead of a generic
  "invalid blueprint input".
- **`create-user` could not be scripted.** It now takes `NEW_USER_PASSWORD`
  from the environment and can set "must change password", which is what lets
  the clean slate be made without a terminal.

## Made deterministic (PR #71's two flaky checks)

Both were test races, not application faults; the behaviour was confirmed by
hand in the browser. `e2e/suite.mjs` now waits for a denied page to render
before reading it (eight seconds was not always enough on a busy machine),
and waits for the guardian notice rather than reading the body the moment the
greeting appears. Both checks passed twice in a row afterwards.

A third hazard turned up on the last run of the day: on a machine short of
memory a page's renderer can stop answering DevTools altogether — no
JavaScript running, no dialog open, simply no reply — and the harness waited
for it for ever, because a DevTools command had no deadline. `e2e/cdp.mjs`
now gives every command one (`E2E_CDP_TIMEOUT_MS`, 45 s), so a dead page
fails its own step with the reason instead of hanging the suite, and the page
sweep in `full-school.mjs` writes such a page down as a fault and walks on,
stopping only if it happens four times. The harness also answers a native
`confirm()` or an unsaved-work prompt now and keeps what it said in
`b.dialogs`, where a test can assert on it: three pages register
`beforeunload` handlers, and such a prompt freezes the renderer the same way.

The walk's own API client now waits out the web server's sign-in limit as the
browser harness already did: thirty sign-ins a minute from one address is
fewer than a whole school signing in at once, and nginx answers the rest with
a bare 429 page.

## Found and left alone

- A navigation that lands while the app is refreshing its token signs the
  person out. The refresh cookie and the CSRF token are both replaced on
  every refresh, and the server has rotated them before it answers; a
  navigation cancels that request, so the browser keeps the pair that has
  just been superseded, the next page presents it, and the server answers
  401 and revokes the session as a replay. The walk met this eleven times in
  376 page openings while it opened the next page before the last had
  finished rendering, and none at all once it waited — which is the mechanism
  confirmed from the other side. A person meets it when they click on just as
  the fifteen-minute access token runs out. Auth was left alone, as asked —
  another branch is working there today; the walk signs in again, gives the
  page one more chance, and notes every page where it happened.
- A class that offers two Religion Education courses cannot switch on the
  default fourth-subject rule: it is refused for "multiple religion courses"
  even though every student has a recorded religion choice. The school can
  still record each student's own fourth subject, which is what this run did.
- A non-teaching member of staff with a login cannot have the two records
  joined: `/staff/employees/:id/account-link` takes teaching staff only, so
  the accountant appears on the staff list without a login and in Users
  without an employee record.
- A 500 from the API is logged nowhere, which is why the routine PDF failure
  above took a container-side reproduction to diagnose. Worth a line of
  logging at the point a 500 is answered; not changed here because that is
  the shared response path of every endpoint.
- Nothing in auth, password reset or email was touched: another branch is
  adding Gmail recovery today.

## Tests

- `e2e/full-school.mjs`: 191 of 191 checks on a clean slate.
- `e2e/suite.mjs` 130/130, `e2e/qa-sweep.mjs` 220 page visits with no
  findings, `e2e/narrow-phones.mjs` 15/15, all on a freshly seeded demo
  school on the same stack, and `node --test e2e/cdp.test.mjs` 12/12 for the
  harness itself. (A second `suite.mjs` run on the same seed fails
  its attendance block, as it always has: that suite expects a fresh seed.)
- Go: `go vet` and `go test` for the touched packages — `internal/documents`,
  `internal/blueprints`, `internal/people`, `internal/httpapi`,
  `cmd/create-user` — on a freshly created database.
- Frontend: `npm run build`, `npm run check:i18n` (4354 EN / 4352 BN keys),
  `npm run test:unit` (24 tests).

Only the `fbqa-cp1b` stack on 127.0.0.1:8092 was used. Nothing was pushed,
merged or deployed; no migration was added.
