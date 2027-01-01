-- quader:phase expand
--
-- The request figures of the two built-in profiles of a Bastion (usage-and-limits.md R-LIM-046, Q-LIM-60490): the hour is what the
-- rate admits in an hour, 50 x 3,600 and 200 x 3,600, so the rate is the bound; the anonymous burst is the flood
-- protection's (bastion.md R-BAS-092), which holds one anonymous dotnet restore of 1,000 packages, 2,001 requests. A figure an
-- administrator changed keeps its value: only a value 00147 wrote is replaced (as in 00143, Q-LIM-297). The trigger
-- limit_profile_bastion_revision (00147) raises the revision of every registration whose place names the profile, so each Bastion
-- takes the figures with its next handshake.

UPDATE limit_profile SET
    requests_burst    = CASE WHEN requests_burst = 1250 THEN 2500 ELSE requests_burst END,
    requests_per_hour = CASE WHEN requests_per_hour = 20000 THEN 180000 ELSE requests_per_hour END,
    version = version + 1, updated_at = now()
 WHERE builtin AND key = 'bastion-anonymous'
   AND (requests_burst = 1250 OR requests_per_hour = 20000);

UPDATE limit_profile SET
    requests_per_hour = 720000,
    version = version + 1, updated_at = now()
 WHERE builtin AND key = 'bastion-signed-in'
   AND requests_per_hour = 100000;
