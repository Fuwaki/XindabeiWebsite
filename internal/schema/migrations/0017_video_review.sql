-- Preserve historical scores and voids. Only newly submitted attempts need review.
ALTER TABLE race_submissions
    ADD COLUMN review_status text NOT NULL DEFAULT 'approved',
    ADD COLUMN reviewed_by bigint REFERENCES users(id),
    ADD COLUMN reviewed_at timestamptz,
    ADD COLUMN rejection_reason text NOT NULL DEFAULT '';

ALTER TABLE race_submissions
    ALTER COLUMN review_status SET DEFAULT 'pending',
    ALTER COLUMN valid SET DEFAULT false,
    ADD CHECK (review_status IN ('pending', 'approved', 'rejected')),
    ADD CHECK (NOT valid OR review_status = 'approved'),
    ADD CHECK ((reviewed_by IS NULL) = (reviewed_at IS NULL)),
    ADD CHECK (review_status <> 'pending' OR reviewed_by IS NULL),
    ADD CHECK (CASE WHEN review_status = 'rejected'
        THEN reviewed_by IS NOT NULL AND length(btrim(rejection_reason)) BETWEEN 1 AND 200
        ELSE rejection_reason = '' END);

CREATE INDEX race_submissions_pending ON race_submissions(id) WHERE review_status = 'pending';
CREATE INDEX race_submissions_reviewed ON race_submissions(reviewed_by, reviewed_at DESC, id DESC)
    WHERE reviewed_by IS NOT NULL;
