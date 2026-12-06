-- Teachers and staff set their own photo, and the school decides whether it
-- needs approval first.
--
-- * A school setting turns approval on or off, off by default: with it off the
--   photo an employee sets applies at once, which is how staff photos have
--   always worked here; with it on the photo waits for the head teacher or the
--   administrator, the way a student's photo waits for their class teacher.
-- * An administrator setting or removing any employee's photo always applies
--   at once: that is the office correcting a record, not a self-service
--   upload. A reviewer's own photo applies at once too, because waiting for
--   themselves to approve it would say nothing.
-- * One submission per employee, and it holds the image only while the image
--   is waiting. Approval copies it into employee_photos — the live photo that
--   every avatar and every document reads — and keeps no second copy.

ALTER TABLE school_settings ADD COLUMN staff_photo_approval boolean NOT NULL DEFAULT false;

CREATE TABLE employee_photo_submissions (
    employee_id uuid PRIMARY KEY REFERENCES employees(id) ON DELETE CASCADE,
    status text NOT NULL CHECK (status IN ('pending', 'approved', 'rejected')),
    content bytea CHECK (content IS NULL OR octet_length(content) BETWEEN 1 AND 524288),
    reason text NOT NULL DEFAULT '' CHECK (reason = btrim(reason) AND char_length(reason) <= 300),
    submitted_by uuid REFERENCES users(id) ON DELETE SET NULL,
    submitted_at timestamptz NOT NULL DEFAULT now(),
    reviewed_by uuid REFERENCES users(id) ON DELETE SET NULL,
    reviewed_at timestamptz,
    CONSTRAINT employee_photo_submissions_content_ck CHECK ((status = 'approved') = (content IS NULL)),
    CONSTRAINT employee_photo_submissions_reason_ck CHECK ((status = 'rejected') = (reason <> '')),
    CONSTRAINT employee_photo_submissions_review_ck CHECK ((status = 'pending') = (reviewed_at IS NULL))
);
CREATE INDEX employee_photo_submissions_pending_idx ON employee_photo_submissions (submitted_at) WHERE status = 'pending';

INSERT INTO permissions (id, description) VALUES
    ('staff:photo_review', 'Approve or reject staff photos (head teacher and administrator)')
ON CONFLICT (id) DO NOTHING;
INSERT INTO role_permissions (role_id, permission_id) VALUES
    ('admin', 'staff:photo_review'), ('head_teacher', 'staff:photo_review')
ON CONFLICT DO NOTHING;
