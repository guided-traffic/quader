-- quader:phase expand
--
-- The arrivals a signature's row has seen (signatures.md R-SIG-011, Q-SIG-494): the commit of a blob the row waits for, as its subject,
-- its object or a blob its object is read with, adds one on every row it concerns that is due or that it makes due
-- (SignatureBlobArrived). A check carries the count it read with its row, and its deferral is written only while the count is unchanged
-- (SignatureDefer), so a check in flight never undoes an arrival committed after its read: the row stays due as the arrival left it. No
-- CHECK: only that statement writes the column, by adding one.
ALTER TABLE signatures ADD COLUMN arrivals bigint NOT NULL DEFAULT 0;
