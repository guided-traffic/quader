-- quader:phase expand
--
-- A blocked signer's value has at most 2,048 bytes, as the longest key identifier of a signature, and its issuer 512 (signatures.md
-- R-SIG-020, Q-SIG-125110): the block of a signer is one key of an index, whose size counts bytes.
ALTER TABLE signature_blocks
    DROP CONSTRAINT signature_blocks_value_check,
    ADD CONSTRAINT signature_blocks_value_check CHECK (octet_length(value) BETWEEN 1 AND 2048),
    DROP CONSTRAINT signature_blocks_check,
    ADD CONSTRAINT signature_blocks_issuer_check CHECK (issuer IS NULL OR (octet_length(issuer) BETWEEN 1 AND 512 AND kind = 'identity'));
