# Teachers and staff set their own photo — 2026-12-06

Branch `feature/staff-photo`, cut from `main` at 5c2e7ac. Migration
`1766_staff_photo_approval.sql`.

## What was missing

A member of staff could not set their own photo from their profile, so the
banner and the header avatar showed initials. The office could store a photo
on the employee record, and every avatar surface already read it, but nobody
could choose their own, and the school had no way to ask that staff photos be
looked at first the way students' are.

## What this adds

- **Own photo, with the crop step students use.** The profile banner carries
  *Add photo* / *Change photo* / *Remove photo*. A chosen file opens
  `PhotoCropper` — the same frame, zoom and guidance the student flow uses —
  and the cropped square is sent as JPEG. The cropper's confirm button now
  takes a label, so it reads *Save photo* when the photo applies at once and
  *Send for approval* when it has to wait.
- **A school setting decides.** `school_settings.staff_photo_approval`,
  default **off**: a photo a member of staff sets for themselves goes into use
  at once, which is how this school's staff photos have always worked. Turned
  on, it waits for the head teacher or the administrator. Two changes never
  wait: a photo the office sets or removes on an employee record, and a
  reviewer's own photo, because waiting for themselves to approve it would say
  nothing.
- **A queue beside the students' one.** `employee_photo_submissions` holds the
  image only while it waits; approving copies it into `employee_photos` (the
  live photo every avatar and document reads) and nulls the content, so no
  second copy of a photo in use is kept. Rejecting needs a reason of 1–300
  characters, which the member of staff reads on their own profile. Permission
  `staff:photo_review` (administrator and head teacher) guards the queue; the
  section hides itself for anyone the server refuses. Every submit, approval
  and rejection is audited.
- **The photo follows the person.** Header and user menu, profile banner,
  staff list and documents already read `employee_photos`; routine teacher
  cards and the class-teacher card on the sections page now carry the avatar
  too, so `teacher_photo_version` and `photo_version` were added to the
  routine and class-teacher payloads. No PDF template prints a staff photo
  today (only signatures, from `employee_signatures`), so no template changed.
- **No hard refresh.** Every photo address carries the stored version, so a
  new photo is a new URL that no cache can answer with the old one. Saving,
  removing and approving invalidate the profile, staff list, avatar, routine
  and class-teacher queries, so the open page updates in place. Removing a
  photo brings the initials back the same way.
- **EN/BN, 360 px, light and dark**, including the new setting, the waiting
  notice, the rejection reason and the review queue.

## Schema (migration 1766)

`school_settings.staff_photo_approval boolean NOT NULL DEFAULT false`, the
`employee_photo_submissions` table (one row per employee, `pending` /
`approved` / `rejected`, with check constraints tying content to *not
approved*, a reason to *rejected* and `reviewed_at` to *not pending*), a
partial index on the waiting rows, and the `staff:photo_review` permission
granted to `admin` and `head_teacher`. `admin/reset.go` reviewed the new
migration and table.

## Tests

- `TestPostgresStaffPhotoApproval` (httpapi, integration): own photo only,
  administrator may change any, the setting both ways, the waiting image, a
  rejection and its reason, re-approval refused with `not_pending`, approval
  replacing the live photo and dropping the stored copy, the office never
  waiting, and a reviewer's own photo never waiting.
- Touched Go packages on a fresh database: `staff`, `school`, `people`,
  `database`, `httpapi`, `routine`, and `admin` on its own database. Green.
  `TestPostgresCombinedCohortPlanning` was skipped: it wants a disposable
  PostgreSQL on 127.0.0.1:55415, which this machine's Docker rule forbids.
- Frontend: `tsc --noEmit`, `check:i18n` (4427 EN / 4425 BN), `build`,
  `test:unit` 24/24, `npm audit --omit=dev` 0 vulnerabilities.
- On a fresh `fbqa-cp1b` demo seed: `e2e/suite.mjs` 130/130,
  `e2e/profile-redesign.mjs` 49/49, and the new `e2e/staff-photo.mjs` 56/56,
  which drives the real crop step, both settings, the queue, the permission
  refusals and every avatar surface. Screenshots in
  `Fly_Birds_QA_env\shots-staff-photo\`.
