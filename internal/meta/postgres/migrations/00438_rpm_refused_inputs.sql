-- quader:phase expand
--
-- refused_inputs is the fingerprint of the inputs whose merge a root of a virtual RPM repository refused because its members list more
-- together than one folder holds (formats/rpm.md Q-RPM-114530), in the form of inputs. While the inputs are the same, an automatic build
-- records its check and merges nothing. Any other failure and a publication clear it.
ALTER TABLE rpm_roots ADD COLUMN refused_inputs text;
