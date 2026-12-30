-- A durable, non-identifying admission counter. No scan/reclassification of
-- existing users. Only successful public activations AFTER this migration count.
CREATE TABLE public_beta_seats (
 singleton boolean PRIMARY KEY CHECK (singleton),
 seat_limit integer NOT NULL CHECK (seat_limit BETWEEN 0 AND 100000),
 admitted integer NOT NULL CHECK (admitted BETWEEN 0 AND 100000),
 exhausted boolean NOT NULL
);
INSERT INTO public_beta_seats VALUES (true,50,0,false);

-- Previously retained 24-hour reservations have unknown purpose: charge them
-- to the verification pool conservatively. Older discarded attempts cannot
-- be reconstructed; operators must reconcile provider history at cutover.
ALTER TABLE auth_mail_attempts ADD COLUMN purpose text NOT NULL DEFAULT 'verify'
 CHECK (purpose IN ('verify','reset'));
