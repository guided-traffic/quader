-- quader:phase expand
--
-- The exploit-probability enrichment (vulnerability-scanning.md R-VULN-030, Q-VULN-372): the scores of the daily EPSS file, one row per
-- CVE in units of 1/100,000 (the file's five decimal places), and the model and the day the scores are of. vuln-sync-epss replaces both
-- in one transaction; a failed run leaves the last good file. A finding's score is read from these rows when it is listed, as the
-- maximum over the CVE names of its alias group, and never copied into the advisories or the findings: the file changes almost every
-- score every day (Q-VULN-372). Both tables are transient: public data the next run fetches again (R-VULN-026).
CREATE TABLE vuln_epss (
    cve_id      text PRIMARY KEY,
    epss        integer NOT NULL CHECK (epss BETWEEN 0 AND 100000),
    percentile  integer NOT NULL CHECK (percentile BETWEEN 0 AND 100000)
);

CREATE TABLE vuln_epss_file (
    only_row       boolean PRIMARY KEY DEFAULT true CHECK (only_row),
    model_version  text NOT NULL,
    score_date     date NOT NULL
);
