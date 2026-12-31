-- quader:phase expand
--
-- When the refresh ran that the public Sigstore root or npm's keys are held for after a restore (signatures.md R-SIG-041, Q-SIG-55600): the
-- latest of the replayed refreshes that set the hold or raised it, NULL while nothing is held. A release built after it ends the hold
-- whatever its number, since the update repository may start its numbers again (00401).
ALTER TABLE signature_settings ADD COLUMN roots_held_at timestamptz NULL;
