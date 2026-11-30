#!/usr/bin/env bash
# Collects the state of the kind cluster of a failed e2e leg into a directory, for the artifact `e2e-cluster-state-<set>` (the
# step "Cluster state (failure only)" of every leg in .github/workflows, which runs nothing but this script). It runs after the
# tests, on the cluster that is still up.
#
#   cluster-state.sh <dir>
#
# Per namespace of the cluster, every one it holds at the end (the cluster is created for the job, so none is noise, and a
# namespace a set adds - a Bastion's, a second installation, a gateway - is never missing from a list):
#   pods-<ns>.txt, describe-<ns>.txt, events-<ns>.txt, jobs-<ns>.yaml
# and the pod logs of deploy/dev/cluster-logs.sh, which names the namespaces whose logs are kept; then the nodes, the release
# quader's Helm status, the host's containers and the profile's own logs (.dev/logs).
#
# Environment: QUADER_DEV_CLUSTER (default the checkout's cluster, dev-tag.sh --cluster), as in cluster-logs.sh. Every command may
# fail without stopping the others: what is collected is what the cluster still answers.
set -u
dir="${1:?usage: cluster-state.sh <dir>}"
here="$(dirname "${BASH_SOURCE[0]}")"
ctx="kind-${QUADER_DEV_CLUSTER:-$("$here/dev-tag.sh" --cluster)}"
mkdir -p "$dir"
kubectl config get-contexts > "$dir/contexts.txt" 2>&1 || true
for ns in $(kubectl --context "$ctx" get namespaces -o jsonpath='{.items[*].metadata.name}' 2>/dev/null); do
  kubectl --context "$ctx" -n "$ns" get pods -o wide > "$dir/pods-$ns.txt" 2>&1 || true
  kubectl --context "$ctx" -n "$ns" describe pods > "$dir/describe-$ns.txt" 2>&1 || true
  kubectl --context "$ctx" -n "$ns" get events --sort-by=.lastTimestamp > "$dir/events-$ns.txt" 2>&1 || true
  kubectl --context "$ctx" -n "$ns" get jobs -o yaml > "$dir/jobs-$ns.yaml" 2>&1 || true
done
"$here/cluster-logs.sh" "$dir"
kubectl --context "$ctx" get nodes -o wide > "$dir/nodes.txt" 2>&1 || true
helm --kube-context "$ctx" -n quader status quader > "$dir/helm-status.txt" 2>&1 || true
docker ps -a > "$dir/docker-ps.txt" 2>&1 || true
cp -r .dev/logs "$dir/dev-logs" 2>/dev/null || true
