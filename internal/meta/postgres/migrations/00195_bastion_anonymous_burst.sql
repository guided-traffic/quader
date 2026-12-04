-- quader:phase expand
--
-- The Internet preset's anonymous flood figures hold a dotnet restore of 1,000 packages from one address (bastion.md R-BAS-092, measured
-- on 2026-12-04 in developer/bastion.md): a burst of 2,500 requests and 2,500 misses a minute, from 1,000 and 1,000. A new registration
-- gets them as the column's default, as internal/bastionmain holds them (internetFlood). A registration whose anonymous figures are the
-- former preset's gets the new ones and keeps every other figure; one whose figures an administrator changed keeps them, as the step of
-- the built-in limit profiles keeps an administrator's value (usage-and-limits.md Q-LIM-297). The revision trigger raises the
-- registration's revision, so its Bastion applies the figures at its next handshake.
ALTER TABLE bastion
    ALTER COLUMN limits_flood SET DEFAULT
        '{"anonymous": {"requestsPerSecond": 50, "burst": 2500, "missesPerMinute": 2500},
          "authenticated": {"requestsPerSecond": 200, "burst": 4000, "missesPerMinute": 4000},
          "gui": {"requestsPerSecond": 20, "burst": 100},
          "failedAuth": {"maxFailures": 20, "windowSeconds": 600, "timeoutSeconds": 900},
          "blocking": {"threshold": 3000, "windowSeconds": 60, "durationSeconds": 900, "maxDurationSeconds": 86400},
          "exemptNetworks": []}';

UPDATE bastion
   SET limits_flood = jsonb_set(limits_flood, '{anonymous}', '{"requestsPerSecond": 50, "burst": 2500, "missesPerMinute": 2500}')
 WHERE limits_flood -> 'anonymous' = '{"requestsPerSecond": 50, "burst": 1000, "missesPerMinute": 1000}';
