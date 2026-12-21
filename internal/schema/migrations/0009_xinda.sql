-- Existing races keep their original scoring and visibility.
ALTER TABLE races ADD COLUMN xinda boolean NOT NULL DEFAULT false,
 ADD COLUMN pending_schedule boolean NOT NULL DEFAULT false,
 ALTER COLUMN reg_start DROP NOT NULL,
 ALTER COLUMN reg_end DROP NOT NULL,
 ALTER COLUMN submit_limit DROP NOT NULL,
 ADD CHECK ((NOT pending_schedule AND reg_start IS NOT NULL AND reg_end IS NOT NULL AND submit_limit IS NOT NULL)
   OR (pending_schedule AND xinda AND NOT board AND NOT self_submit AND reg_start IS NULL AND reg_end IS NULL
       AND submit_start IS NULL AND submit_end IS NULL AND submit_limit IS NULL));

ALTER TABLE race_submissions
 ADD COLUMN consent boolean NOT NULL DEFAULT false,
 ADD COLUMN published boolean NOT NULL DEFAULT false CHECK (NOT published OR consent),
 ADD COLUMN raw_seconds numeric(12,3),
 ADD COLUMN own_driver boolean NOT NULL DEFAULT false,
 ADD COLUMN parking_fault boolean NOT NULL DEFAULT false,
 ADD COLUMN missed_loops integer NOT NULL DEFAULT 0 CHECK (missed_loops >= 0),
 ADD COLUMN wrong_crossings integer NOT NULL DEFAULT 0 CHECK (wrong_crossings >= 0),
 ADD COLUMN obstacle_removed boolean NOT NULL DEFAULT false,
 ADD CONSTRAINT computed_time CHECK (
   (raw_seconds IS NULL AND NOT own_driver AND NOT parking_fault AND missed_loops=0 AND wrong_crossings=0 AND NOT obstacle_removed)
   OR (raw_seconds IS NOT NULL AND raw_seconds > 0 AND score > 0 AND NOT (own_driver AND obstacle_removed)
     AND score = raw_seconds - 5*own_driver::int + 20*parking_fault::int
       + 30::numeric*(missed_loops::numeric + wrong_crossings) + 40*obstacle_removed::int)
 );
