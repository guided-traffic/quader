#!/usr/bin/env python3
"""The client side of the cross-site drill (ha-and-helm.md R-HA-026). Standard library only.

  forward  the DNS name of server.base_url: a TCP forwarder on a loopback port whose target (host:port) is read from a file at
           every new connection, so writing the file is the move of the name to the other site (a TTL of zero).
  publish  the npm publish loop: one package of one version per request, the request libnpmpublish sends, until a stop file
           exists; one JSON line per request with the time it was sent, the time its answer arrived and the status.
  check    every acknowledged package at the recovery site: its package document and its tarball, the status of each.
  report   the run's numbers from its record: RPO and RTO with their parts, and the acceptance of R-HA-026 package by package.
"""
import argparse
import asyncio
import base64
import hashlib
import io
import json
import os
import ssl
import sys
import tarfile
import time
import urllib.error
import urllib.request


def now_ms():
    return int(time.time() * 1000)


# forward ---------------------------------------------------------------------------------------------------------------------

async def pipe(reader, writer):
    try:
        while data := await reader.read(65536):
            writer.write(data)
            await writer.drain()
    except (ConnectionError, OSError):
        pass
    finally:
        writer.close()


def forward(args):
    async def handle(client_r, client_w):
        with open(args.target_file) as f:
            host, port = f.read().strip().rsplit(":", 1)
        try:
            up_r, up_w = await asyncio.wait_for(asyncio.open_connection(host, int(port)), 5)
        except (OSError, asyncio.TimeoutError):
            client_w.close()
            return
        await asyncio.gather(pipe(client_r, up_w), pipe(up_r, client_w))

    async def main():
        server = await asyncio.start_server(handle, "127.0.0.1", args.listen)
        async with server:
            await server.serve_forever()

    asyncio.run(main())


# publish ---------------------------------------------------------------------------------------------------------------------

def tarball(name, version):
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode="w:gz") as tf:
        for fname, content in (("package.json", json.dumps({"name": name, "version": version})), ("README.md", f"# {name}\n")):
            data = content.encode()
            info = tarfile.TarInfo("package/" + fname)
            info.size, info.mode = len(data), 0o644
            tf.addfile(info, io.BytesIO(data))
    return buf.getvalue()


def publish_body(name, version):
    tgz = tarball(name, version)
    integrity = "sha512-" + base64.b64encode(hashlib.sha512(tgz).digest()).decode()
    shasum = hashlib.sha1(tgz).hexdigest()  # noqa: S324 - the npm document's field
    manifest = {"name": name, "version": version, "_id": f"{name}@{version}",
                "dist": {"integrity": integrity, "shasum": shasum, "tarball": f"http://x/{name}/-/{name}-{version}.tgz"}}
    return json.dumps({"_id": name, "name": name, "dist-tags": {"latest": version}, "versions": {version: manifest}, "access": None,
                       "_attachments": {f"{name}-{version}.tgz": {"content_type": "application/octet-stream",
                                                                  "data": base64.b64encode(tgz).decode(), "length": len(tgz)}}}).encode()


def context(ca):
    return ssl.create_default_context(cafile=ca)


def request(url, token, ctx, method="GET", body=None, timeout=10):
    rq = urllib.request.Request(url, data=body, method=method)
    rq.add_header("Authorization", "Bearer " + token)
    if body is not None:
        rq.add_header("Content-Type", "application/json")
    try:
        with urllib.request.urlopen(rq, context=ctx, timeout=timeout) as r:
            return r.status, r.read()
    except urllib.error.HTTPError as e:
        return e.code, e.read()
    except (urllib.error.URLError, OSError, TimeoutError) as e:
        return 0, str(e).encode()


def publish(args):
    token = open(args.token_file).read().strip()
    ctx = context(args.ca)
    i = args.start
    with open(args.out, "a") as out:
        while not os.path.exists(args.stop_file):
            name = f"{args.prefix}-{i:05d}"
            sent = now_ms()
            status, body = request(f"{args.base}/{name}", token, ctx, "PUT", publish_body(name, "1.0.0"))
            rec = {"name": name, "sent_ms": sent, "ack_ms": now_ms(), "status": status}
            if status == 0 or status >= 400:
                rec["error"] = body[:200].decode(errors="replace")
            out.write(json.dumps(rec) + "\n")
            out.flush()
            i += 1
            time.sleep(args.interval)


# check -----------------------------------------------------------------------------------------------------------------------

def check(args):
    token = open(args.token_file).read().strip()
    ctx = context(args.ca)
    acked = [json.loads(line) for line in open(args.acks)]
    acked = [r for r in acked if 200 <= r["status"] < 300 and r["ack_ms"] <= args.before_ms]
    # every package site b's database holds is asked for too: one committed at site a and answered after the cut, or never, is in
    # the lag window as much as an acknowledged one
    held = [line.split("\t")[0] for line in open(args.lag) if line.strip()]
    names = {r["name"] for r in acked}
    acked += [{"name": n, "ack_ms": None} for n in sorted(held) if n not in names]
    results = []
    for r in acked:
        doc_status, body = request(f"{args.base}/{r['name']}", token, ctx)
        tgz_status = None
        if doc_status == 200:
            tgz_status, _ = request(f"{args.base}/{r['name']}/-/{r['name']}-1.0.0.tgz", token, ctx)
        results.append({"name": r["name"], "ack_ms": r["ack_ms"], "document": doc_status, "tarball": tgz_status})
    json.dump(results, open(args.out, "w"), indent=1)
    print(json.dumps({"checked": len(results)}))


# report ----------------------------------------------------------------------------------------------------------------------

def report(args):
    run = args.run
    t = json.load(open(os.path.join(run, "timings.json")))
    cut = t["cut"]
    acks = [json.loads(line) for line in open(os.path.join(run, "publish.jsonl"))]
    ok = [r for r in acks if 200 <= r["status"] < 300]
    before = [r for r in ok if r["ack_ms"] <= cut]
    after = [r for r in ok if r["ack_ms"] > cut]
    lag = dict(line.rstrip("\n").split("\t") for line in open(os.path.join(run, "lag-state.tsv")) if line.strip())
    checked = {c["name"]: c for c in json.load(open(os.path.join(run, "check.json")))}

    not_in_db = [r for r in before if r["name"] not in lag]
    not_in_bucket = [r for r in before if lag.get(r["name"]) == "f"]
    rpo_db = max((cut - r["ack_ms"] for r in not_in_db), default=0)
    rpo_blob = max((cut - r["ack_ms"] for r in not_in_bucket), default=0)
    max_lag = max(rpo_db, rpo_blob)

    def answer(c):
        return c["tarball"] if c["document"] == 200 else c["document"]

    # the package whose distance is max lag is itself in the window: outside is more than max lag before the cut
    outside = [r for r in before if cut - r["ack_ms"] > max_lag]
    # the lag window: acknowledged at most max lag before the cut, or held by site b's database without a copy on its connection
    window = {r["name"] for r in before if cut - r["ack_ms"] <= max_lag} | {n for n, present in lag.items() if present == "f"}
    inside = [{"name": n} for n in sorted(window)]
    tally = lambda rs: {str(k): sum(1 for r in rs if answer(checked[r["name"]]) == k) for k in sorted({answer(checked[r["name"]]) for r in rs}, key=str)}
    out = {
        "published": len(acks), "acknowledged": len(ok), "acknowledged_before_cut": len(before), "acknowledged_at_site_b": len(after),
        "publish_failures_during_failover": sum(1 for r in acks if not 200 <= r["status"] < 300),
        "db": {"last_replay_before_cut_ms": cut - t["last_replay"], "acknowledged_not_replicated": len(not_in_db), "rpo_ms": rpo_db},
        "bucket": {"acknowledged_without_copy_at_site_b": len(not_in_bucket), "rpo_ms": rpo_blob},
        "rpo_ms": max_lag,
        "rto_ms": {"total": t["served"] - t["kill"], "kill": cut - t["kill"], "promote": t["promoted"] - cut, "move_name": t["moved"] - t["promoted"],
                   "post_restore": t["post_restored"] - t["moved"], "scale_up": t["scaled_up"] - t["post_restored"],
                   "first_served": t["served"] - t["scaled_up"]},
        "acceptance": {
            "outside_window": {"packages": len(outside), "answers": tally(outside),
                               "all_install": all(answer(checked[r["name"]]) == 200 for r in outside)},
            "inside_window": {"packages": len(inside), "answers": tally(inside),
                              "names": sorted(window),
                              "never_404": all(answer(checked[r["name"]]) != 404 for r in inside)},
        },
    }
    print(json.dumps(out, indent=1))


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = p.add_subparsers(dest="cmd", required=True)
    f = sub.add_parser("forward")
    f.add_argument("--listen", type=int, required=True)
    f.add_argument("--target-file", required=True)
    for name in ("publish", "check"):
        s = sub.add_parser(name)
        s.add_argument("--base", required=True, help="the repository's npm address, https://localhost:<port>/api/npm/<project>/<repo>")
        s.add_argument("--token-file", required=True)
        s.add_argument("--ca", required=True)
    pub = sub.choices["publish"]
    pub.add_argument("--out", required=True)
    pub.add_argument("--stop-file", required=True)
    pub.add_argument("--prefix", default="drill")
    pub.add_argument("--start", type=int, default=0)
    pub.add_argument("--interval", type=float, default=0.1)
    chk = sub.choices["check"]
    chk.add_argument("--acks", required=True)
    chk.add_argument("--before-ms", type=int, default=sys.maxsize)
    chk.add_argument("--lag", required=True, help="lag-state.tsv: the packages site b's database holds")
    chk.add_argument("--out", required=True)
    rep = sub.add_parser("report")
    rep.add_argument("--run", required=True)
    args = p.parse_args()
    {"forward": forward, "publish": publish, "check": check, "report": report}[args.cmd](args)


if __name__ == "__main__":
    main()
