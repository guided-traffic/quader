-- quader:phase expand
--
-- The request figures of four built-in profiles (usage-and-limits.md R-LIM-010, Q-LIM-15190): the hour of Anonymous, Restricted and
-- Standard is what the rate admits in an hour, 50 x 3,600 and 200 x 3,600, so the rate is the bound; Technical's is 2,000,000, about
-- twice the requests of the 2,000 jobs the page promises. The burst of Anonymous and Restricted is 2,500, which holds one dotnet
-- restore of 1,000 packages, 2,001 requests, and Restricted has Anonymous's rate. A figure an administrator changed keeps its value:
-- only the built-in value that stood before is replaced (as in 00143, Q-LIM-297). The trigger limit_profile_bastion_revision (00147)
-- raises the revision of every registration whose place names a profile, so each Bastion takes the figures with its next handshake.

UPDATE limit_profile SET
    requests_burst    = CASE WHEN requests_burst = 1000 THEN 2500 ELSE requests_burst END,
    requests_per_hour = CASE WHEN requests_per_hour = 20000 THEN 180000 ELSE requests_per_hour END,
    version = version + 1, updated_at = now()
 WHERE builtin AND key = 'anonymous'
   AND (requests_burst = 1000 OR requests_per_hour = 20000);

UPDATE limit_profile SET
    requests_per_second = CASE WHEN requests_per_second = 100 THEN 50 ELSE requests_per_second END,
    requests_burst      = CASE WHEN requests_burst = 1000 THEN 2500 ELSE requests_burst END,
    requests_per_hour   = CASE WHEN requests_per_hour = 25000 THEN 180000 ELSE requests_per_hour END,
    version = version + 1, updated_at = now()
 WHERE builtin AND key = 'restricted'
   AND (requests_per_second = 100 OR requests_burst = 1000 OR requests_per_hour = 25000);

UPDATE limit_profile SET
    requests_per_hour = 720000,
    version = version + 1, updated_at = now()
 WHERE builtin AND key = 'standard'
   AND requests_per_hour = 100000;

UPDATE limit_profile SET
    requests_per_hour = 2000000,
    version = version + 1, updated_at = now()
 WHERE builtin AND key = 'technical'
   AND requests_per_hour = 1000000;
