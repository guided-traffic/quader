"""Cherry-picks a builder's series onto the landing branch and resolves the conflicts that recur when packages land side by side.

    python3 hack/lander/pick.py <commit>...        pick each commit in order
    python3 hack/lander/pick.py                    continue a pick that stopped, after the remaining files were resolved by hand

Run from the root of the checkout that holds the landing branch. A conflict is resolved only where its shape is known:

- a Markdown page under docs/ and the migration checksums: both sides kept, ours first, where both only added lines at one place
  (the conflict's base, which the picks show in the diff3 style, is empty); where both changed the same lines (a status paragraph
  each package rewrote) or both created the page (two manual pages of one format), keeping both doubles the text, so the series stops; a page that carries its heading "What this does not
  cover" twice after keeping both stops it as well (order the blocks by hand);
- docs/coverage/: ours, written again by the coverage generator below;
- web/src/locale/messages.de.xlf: merged unit by unit by xlf_merge.py; messages.xlf: ours, extracted again by make web-i18n.

Anything else stops the series with the files to resolve by hand. After a resolved pick the generated files are written again
(go run ./internal/tools/coverage: the coverage pages and the index of docs/decisions.md; make web-i18n when a translation file
conflicted; only docs/ and the translation files are added, never an untracked file elsewhere) and the pick continues.
"""

import os
import re
import subprocess
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
GAPS_HEADING = re.compile(r"^## What this does not cover", re.M)
CONFLICT = re.compile(
    r"^<<<<<<< [^\n]*\n(.*?)^(?:\|\|\|\|\|\|\| [^\n]*\n(.*?))?^=======\n(.*?)^>>>>>>> [^\n]*\n",
    re.M | re.S,
)


def git(*args, check=False):
    # diff3 shows a conflict's base, which tells added lines (an empty base) from lines both sides changed
    return subprocess.run(["git", "-c", "merge.conflictStyle=diff3", *args], capture_output=True, text=True, check=check)


def unmerged():
    return [line for line in git("diff", "--name-only", "--diff-filter=U").stdout.splitlines() if line]


def keep_both(path):
    """Keeps both sides of every conflict of path, ours first; False when the result is not plausible."""
    if git("cat-file", "-e", f"CHERRY_PICK_HEAD^:{path}").returncode != 0:
        print(f"{path}: both sides created the file; keeping both would join two pages, so merge them by hand")
        return False
    with open(path, encoding="utf-8") as f:
        text = f.read()
    if any(m.group(2) and m.group(2).strip() for m in CONFLICT.finditer(text)):
        print(f"{path}: both sides changed the same lines; keeping both would double them, so merge them by hand")
        return False
    text = CONFLICT.sub(lambda m: m.group(1) + m.group(3), text)
    if "<<<<<<<" in text or ">>>>>>>" in text:
        return False
    if path.endswith(".md") and len(GAPS_HEADING.findall(text)) > 1:
        print(f"{path}: the heading of its gaps stands twice after keeping both sides; order the blocks by hand")
        return False
    with open(path, "w", encoding="utf-8") as f:
        f.write(text)
    return True


def resolve():
    """Resolves the known conflicts; returns the files left for a person and whether a translation file was touched."""
    manual, xlf = [], False
    for path in unmerged():
        ok = False
        if path.startswith("docs/coverage/"):
            ok = git("checkout", "--ours", "--", path).returncode == 0
        elif (path.startswith("docs/") and path.endswith(".md")) or path.endswith("migration-checksums.txt"):
            ok = keep_both(path)
        elif path == "web/src/locale/messages.de.xlf":
            ok = subprocess.run([sys.executable, os.path.join(HERE, "xlf_merge.py")]).returncode == 0
            xlf = True
        elif path == "web/src/locale/messages.xlf":
            ok = git("checkout", "--ours", "--", path).returncode == 0
            xlf = True
        if ok:
            git("add", "--", path)
        else:
            manual.append(path)
    return manual, xlf


def regenerate(xlf):
    if xlf and subprocess.run(["make", "web-i18n"], capture_output=True).returncode != 0:
        sys.exit("make web-i18n failed; run it by hand and look at its output")
    if subprocess.run(["go", "run", "./internal/tools/coverage"], capture_output=True).returncode != 0:
        sys.exit("the coverage generator failed; run go run ./internal/tools/coverage by hand")
    git("add", "-A", "--", "docs", "web/src/locale")


def finish(commit):
    manual, xlf = resolve()
    if manual:
        print(f"STOP at {commit}: resolve by hand, then run this script again without arguments to continue:")
        for path in manual:
            print("  " + path)
        sys.exit(1)
    regenerate(xlf)
    r = git("-c", "core.editor=true", "cherry-pick", "--continue")
    if r.returncode != 0:
        sys.exit(f"cherry-pick --continue failed at {commit}:\n{r.stderr[-600:]}")
    print(f"picked {commit} with resolved conflicts")


def main(commits):
    if unmerged() or os.path.exists(git("rev-parse", "--git-path", "CHERRY_PICK_HEAD").stdout.strip()):
        finish("the stopped pick")
    for commit in commits:
        r = git("cherry-pick", commit)
        if r.returncode == 0:
            print(f"picked {commit}")
            continue
        if not unmerged():
            sys.exit(f"cherry-pick {commit} failed without a conflict:\n{r.stderr[-600:]}")
        finish(commit)


if __name__ == "__main__":
    main(sys.argv[1:])
