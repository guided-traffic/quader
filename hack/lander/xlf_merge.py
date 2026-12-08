"""Unit-level three-way merge of the German XLIFF during a cherry-pick conflict.

Run in the worktree with the conflict (hack/lander/pick.py calls it): reads the three index stages of web/src/locale/messages.de.xlf, takes ours, replaces a
unit whose text theirs changed against base, drops a unit theirs removed, appends a unit new in theirs, and stops when both sides
changed one unit. messages.xlf, when it conflicts too, is set to ours: `make web-i18n` extracts it again afterwards.
"""
import re
import subprocess
import sys

DE = "web/src/locale/messages.de.xlf"
EN = "web/src/locale/messages.xlf"
UNIT = re.compile(r'    <unit id="([^"]+)">.*?</unit>\n', re.S)


def stage(n, path):
    return subprocess.run(["git", "show", f":{n}:{path}"], capture_output=True, text=True, check=True).stdout


SEG = re.compile(r"<segment.*?</segment>", re.S)


def units(text):
    return {m.group(1): m.group(0) for m in UNIT.finditer(text)}


def seg(unit):
    m = SEG.search(unit)
    return m.group(0) if m else unit


base, ours, theirs = stage(1, DE), stage(2, DE), stage(3, DE)
b, o, t = units(base), units(ours), units(theirs)
changed = [k for k in t if k in b and seg(t[k]) != seg(b[k])]
added = [k for k in t if k not in b and k not in o]
removed = [k for k in b if k not in t]

out = ours
for k in changed:
    if k in o:
        if seg(o[k]) != seg(b[k]) and seg(o[k]) != seg(t[k]):
            sys.exit(f"both sides changed the unit {k}")
        out = out.replace(o[k], t[k])
for k in removed:
    if k in o:
        out = out.replace(o[k], "")
tail = "".join(t[k] for k in added)
# The closing tag stands with or without its indentation (an extraction wrote it at the line's start once).
i = [m.start() for m in re.finditer(r"^[ \t]*</file>", out, re.M)][-1]
out = out[:i] + tail + out[i:]
open(DE, "w").write(out)
unmerged = subprocess.run(["git", "diff", "--name-only", "--diff-filter=U"], capture_output=True, text=True, check=True).stdout.split()
if EN in unmerged:
    open(EN, "w").write(stage(2, EN))
print(f"changed {len(changed)}, new {len(added)}, removed {len(removed)}", file=sys.stderr)
