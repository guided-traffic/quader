# ClamAV of the pin CLAMAV_IMAGE for the `vuln` e2e profile, tagged quader-e2e-clamav:<DEV_TAG> and loaded into the nodes by
# deploy/dev/up.sh (values-vuln.yaml names it). It is a test image: never pushed, never named by the chart's documented values. It adds
# one file, the clamd of this directory, ahead of ClamAV's own on the PATH, which the chart's clamd container calls by name: clamd then
# reads the database of a few signatures the end-to-end case deploys (main.cvd, daily.cvd, signed with the tests' key only) as ClamAV's
# unsigned container.
#
#   CLAMAV_IMAGE  the pin of tools/versions.env
ARG CLAMAV_IMAGE

FROM ${CLAMAV_IMAGE}
COPY --chmod=0755 clamd /usr/local/sbin/clamd
