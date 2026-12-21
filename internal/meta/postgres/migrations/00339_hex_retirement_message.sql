-- quader:phase expand
--
-- A retirement's message holds what the platform's yank takes (api-and-ui.md R-API-085, formats/hex.md R-HEX-014): 512 characters, which
-- in UTF-8 are up to 2,048 bytes. The constraint of 00332 counted 512 bytes and refused a shorter message in another script.
ALTER TABLE hex_releases
    DROP CONSTRAINT hex_releases_retired_msg_check,
    ADD CONSTRAINT hex_releases_retired_msg_check CHECK (octet_length(retired_msg) <= 2048);
