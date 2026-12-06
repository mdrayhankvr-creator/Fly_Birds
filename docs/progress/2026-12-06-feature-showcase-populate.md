# A command that fills the showcase school with one school year — 2026-12-06

Branch `feature/showcase-populate`, cut from `origin/main` (`5c2e7ac4`). No
migration: the highest stays `1819`.

`cmd/populate-showcase` fills a school with one realistic, fictional
Bangladeshi school year so every role's screens can be demonstrated by
clicking around. It is additive and idempotent, and it goes through the
ordinary services, so everything it writes passes the same validation the
user interface applies.

## Discovery first, creation second

The command reads what the school already keeps and adds only the
difference. That matters because the showcase school is not empty: it
already runs five classes under its own names (`SIX-06` … `TEN-10`), 22
subjects under real NCTB codes, three streams, and **twelve** sections —
classes 9 and 10 keep one section per stream (`NINE-A-SCIENCE`,
`NINE-B-COMMERCE`, `NINE-C-ARTS`, `TEN-A-SCIENCE`, `TEN-C-ARTS`,
`TEN-D-COMMERCE`).

So `internal/showcase` resolves before it creates:

- **Subjects** by NCTB code, then by English name: `101` Bangla 1st Paper,
  `107`/`108` English, `109` Mathematics, `136`–`139`, `140`/`141`/`146`/
  `152`/`153`, `150` Bangladesh and Global Studies, `154` ICT and the rest.
  Only what is genuinely missing is created — `112` Hindu Religion and Moral
  Education, `147` Physical Education and Health, `148` Arts and Crafts.
- **Classes** by the grade their name stands for, so `SIX-06`, `Class Six`
  and `6` are all recognised as grade six.
- **Sections** as they stand: a class that already runs sections keeps
  exactly those, and the stream of a senior section is read from its code
  (`NINE-B-COMMERCE` is the business section). Sections are only created for
  a class that runs none, which is what happens after a clean slate.
- **Streams** by name, and each stream's subject list is only ever widened,
  never narrowed.
- A subject stored under a bare placeholder name — the school had `RELIGION`
  for code `111` — is given its proper name, because a demonstration reads it
  on every screen. Nothing else of the school's is renamed, re-coded or
  removed: identity, public page, administrators, existing staff, existing
  pupils and their rolls stay as they are.

Rosters are **topped up**, not replaced: a section that holds fewer than 28
pupils gets the difference admitted, and the pupils already on it keep their
rolls, logins and guardians.

## Everything it fills in

Session 2026, Sunday to Thursday, Friday and Saturday off.

- **Staff**: twenty — a head teacher who keeps no timetable, an assistant
  head, seventeen subject teachers and an accountant, with designations,
  qualifications and joining dates, photographs left empty. Logins are issued
  by the staff and people services, which hash the one-time password; the
  passwords exist only in the run's answer and are written to one encrypted
  file (scrypt + AES-256-GCM, the file header as additional data, `O_EXCL`,
  0600). They are never printed, logged or audited.
- **Class routine**, built with the professional class planner: 308 section
  lessons and 30 combined lessons over twelve sections, no teacher, section
  or room wanted twice, nobody above five periods on a day, and every
  section's subject count equal to its frequency. Previewed, saved as a draft
  bound to that preview's digest, previewed again, then published.
- **Combined lessons** for what is chosen rather than taught to a whole
  section: each class keeps two periods where its Muslim pupils sit in the
  Assembly Hall and its Hindu pupils in the Library Hall, and one period
  where its fourth-subject groups are taught side by side in the two
  laboratories and two spare rooms. Classes never keep the same period, so
  the halls, the laboratories and the religion teachers are never wanted in
  two places at once.
- **Four weeks of attendance** at 92 to 96 per cent, with pupils who are
  often late and one who has stopped coming; the staff register for the same
  days, including three days of approved sick leave.
- **Fees**: monthly tuition that rises with the class and a one-off
  examination fee, three months of dues, most of them collected (cashless
  payments carry a transaction reference), and a month of salaries and
  running costs in the ledger.
- **Notices and events**, one public and one marked important; **class
  diaries** in Bangla for every section over the last three school days, with
  a pupil's question and the teacher's reply on the newest Class Six A page.
- **One published Half Yearly Examination** for classes 6 and 9, with CQ,
  MCQ and practical components, every mark entered, every exam published, and
  the results reviewed, approved and published — so transcripts, the
  tabulation sheet and the merit list all have a published version to print.
- **The coming Annual Examination**: a routine placed by the exam planner
  (two sittings a day, invigilation duties assigned), submitted, approved and
  published, with admit cards withheld while fees are owed and two released
  by hand.

## The school day, and one deviation

Sunday to Thursday, seven periods of forty minutes from 08:00, with the
break after the fourth period. The break is **forty-five minutes, not
thirty**, so the day ends at 13:25 rather than 13:30: `ClassPlannerService`
hard-wires `LunchMinutes = 45` (`internal/routine/class_planner.go`) and the
planner screen sends the same figure, so a thirty-minute tiffin would mean
changing shared, validated code that every school's routine already goes
through. The showcase keeps the planner's day and the five periods a day
ceiling per teacher.

## Two things a whole year in one transaction taught us

**The database keeps rules back until commit.** `student_group_choices` and
`students` carry `DEFERRABLE INITIALLY DEFERRED` constraint triggers
(migrations 1814, 1817 and 1701). A rollback never fires them, so a plan
reported a clean run while the real run refused at `COMMIT`, forty-six
minutes in, with no step to blame: class nine pupils get a group choice and,
later in the same transaction, a published result review, and the guard reads
only the end state. `build` now asks the database to settle its deferred
checks after **every** step (`SET CONSTRAINTS ALL IMMEDIATE`, then back to
`DEFERRED`, because the services write a pupil and that pupil's enrolment in
two statements). The step that wrote the rows answers for them, a plan is
worth as much as a real run, and the group choices are checked before any
result exists.

**A fresh school has no statistics.** Because the year is one transaction,
autovacuum sees none of it, so on a school migrated from nothing the planner
goes on estimating a handful of rows per table and the services' own queries
choose plans that take minutes. The annual routine step could not finish
inside twenty-five minutes on a school of ninety-six pupils, while the same
step took under two on a restored school whose statistics were real. `ANALYZE`
after each step sees the transaction's own rows, costs a second or two, and is
rolled back with everything else in a plan: the integration test went from
timing out at 25 minutes to finishing in 15.

**A per-student test in a loop costs minutes.** Every `TermService` method
returns the whole version, and loading a version counted the pupils of each
paper by calling `student_takes_subject` once per pupil and subject — about
6,600 calls, some twenty seconds, for one load, and the annual step loads it
about thirty-five times. Most of those answers do not depend on the pupil at
all, so `term_repository.go` now counts set-based what the rules decide
class-wide — a required subject no group restricts, and a required group
subject through the pupil's own group choice — and leaves the function to
decide only religion, the fourth subject and optionals.

## The planner fix this needed

`ClassPlannerService.Preview` exempted religion and fourth-subject lessons
from a class's weekly frequency when no pupil of a section takes them, but
not **group-restricted** subjects. A school that keeps one section per stream
was therefore asked to timetable Physics for its business section and refused
every plan that did not. `class_planner.go` now puts a group-restricted
subject of a `uses_groups` class in the same special set, with applicability
decided by `student_takes_subject` — the function that already restricts a
required group subject to the students of a stream that takes it. Schools
with mixed sections are unaffected: there every section holds a student of
each stream, so the frequency still applies to all of them.

## What a populated school showed

Against a copy of the newest fbshow backup, restored into `m15b1`:

- The first real run took **fourteen minutes** and wrote the year; the second
  took **eight seconds** and created nothing but the admit card rows a gate
  had been skipping; a third creates nothing at all.
- 308 section lessons and 30 combined lessons, with **no** section, teacher or
  room wanted twice — combined lessons included — and the busiest teacher day
  exactly five periods. Every one of the twelve sections has a published
  routine and 28 pupils.
- Every role signs in and reads its own screens: the teacher's `My routine`
  (22 lessons), nine subject assignments, five invigilation duties; the
  pupil's routine (26 lessons), term results, fee statement; the accountant's
  dues; every dashboard.
- Marksheet EN, marksheet BN, the tabulation sheet for classes 6 and 9, the
  merit list in both languages, a section's admit cards and a pupil's own exam
  routine all render as PDFs (1 to 3 pages each). A pupil who owes fees is
  correctly refused their own card (`admit_card_held`), while the office can
  print the section's.
- The school's own class teachers were already in place for all twelve
  sections, so the command left them alone, as it leaves anything real alone.
  On a school that has none — after a clean slate — it appoints its own.

## Safety

- Default is a **read-only plan**: the whole run happens in a transaction
  that is rolled back, so the reported counts are exact, nothing is kept, and
  the one-time passwords generated along the way are discarded.
- A real run needs `-confirm` **and** `-credentials <file>`; it refuses to
  overwrite a credentials file that exists.
- Every row is recorded in `demo_records` (the table `cmd/seed-demo` already
  uses) under a stable `show/…` reference, so a clean slate removes them and
  a second run adds nothing. Service-level idempotency keys
  (`people.Admit`, `fees.RecordPayment`), "already done" guards and digest
  round trips cover what `demo_records` cannot.
- `deploy/fbshow-populate-showcase.ps1` is the wrapper: read-only plan by
  default; with `-Execute` it takes the ordinary fbshow backup first, verifies
  the dump and the uploads archive, shows the counts, asks for `YES`, runs,
  then copies the credentials file out of the container and removes it from
  inside. `deploy/fbshow-read-showcase-logins.ps1` prints the slips back from that
  file: it copies it into the container, reads it with the passphrase, and
  removes it again, so the passwords never rest inside the container.
  `deploy/install-fbshow-populate-showcase.ps1` installs both beside
  `fbshow/common.ps1` and adds `credentials/` to that folder's `.gitignore`.

## Tests

- `internal/showcase/timetable_test.go` — the weekly plan, with no database:
  every section's week fits and every subject is asked for exactly as often
  as its frequency says; the solved timetable has no clash and no room is
  wanted twice; nobody exceeds five periods a day or the weekly cap, the head
  teacher keeps no timetable, and every class keeps a period for each
  combined lesson it needs.
- `internal/showcase/showcase_integration_test.go` — against a fresh
  database with a school that already has its own class, subject and section:
  the plan runs read-only and keeps nothing; the real run reuses those rows
  rather than copying them, publishes a routine with zero planner issues and
  no double-booked section, publishes results, and a second run creates
  nothing and changes no row count in 33 tables.

The whole Go suite was run on a fresh database, every package, `-p 1`: it
passes in 23 minutes, the showcase integration test included.
`internal/schoolsetup` and `internal/routine` keep their own fixture
databases, and `TestPostgresCombinedCohortPlanning` pins itself to
`127.0.0.1:55415` as a safety guard. Another project's container holds that
port on this machine — the same reason `m15-testdb` cannot start — so that one
test did not run; every other test in its package does.
