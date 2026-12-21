-- quader:phase expand
--
-- When a remote first saw a version of an extension (formats/vsx.md R-VSX-022, Q-VSX-61): the minimum release age counts a version whose
-- upstream document names no timestamp from that moment. A page's later reads keep it (VsxPutVersion leaves it alone); published_at stays
-- the upstream's timestamp alone, never Quader's clock.
ALTER TABLE vsx_versions ADD COLUMN seen_at timestamptz NOT NULL DEFAULT now();
