#!/bin/sh
# The one-shot service s3-setup of deploy/compose/compose.yaml, in Silo's image with its client mc, at every `docker compose up` once Silo
# answers: the bucket quader-blobs, the policy quader that allows that bucket and nothing else, and Quader's own access key with that
# policy. Quader never uses Silo's root credentials. Everything is kept when it exists; nothing is printed but what was created.
set -eu
s=/run/secrets/s3
export HOME=/tmp MC_CONFIG_DIR=/tmp/mc
mkdir -p "$MC_CONFIG_DIR/certs/CAs"
cp "$s/ca.crt" "$MC_CONFIG_DIR/certs/CAs/ca.crt"
# The root credentials reach mc as the alias's variable, not as arguments.
MC_HOST_local="https://$(cat "$s/root-user"):$(cat "$s/root-password")@s3:9000"
export MC_HOST_local

mc --quiet mb --ignore-existing local/quader-blobs

cat > /tmp/policy.json <<'JSON'
{
  "Version": "2012-10-17",
  "Statement": [
    {"Effect": "Allow", "Action": ["s3:*"], "Resource": ["arn:aws:s3:::quader-blobs", "arn:aws:s3:::quader-blobs/*"]}
  ]
}
JSON
mc --quiet admin policy create local quader /tmp/policy.json >/dev/null

id="$(cat "$s/quader-access-key-id")"
if ! mc --quiet admin user info local "$id" >/dev/null 2>&1; then
  mc --quiet admin user add local "$id" "$(cat "$s/quader-secret-access-key")" >/dev/null
  echo "s3-setup: created Quader's access key"
fi
# The image has no grep: the policy is looked for in mc's answer by the shell.
case "$(mc --quiet admin user info local "$id" --json)" in
  *'"policyName":"quader"'*) ;;
  *) mc --quiet admin policy attach local quader --user "$id" >/dev/null ;;
esac
echo "s3-setup: bucket quader-blobs and Quader's access key are ready"
