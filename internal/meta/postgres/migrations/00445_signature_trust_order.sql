-- quader:phase expand
--
-- The trust job takes the trust row of the oldest anchor epoch first and, within one epoch, the lowest signature (signatures.md
-- R-SIG-012). The index of 00098 held the epoch alone; the signature beside it gives a batch its rows in that order without a sort.
DROP INDEX signature_trust_anchor_epoch;
CREATE INDEX signature_trust_anchor_epoch ON signature_trust (anchor_epoch, signature_id);
