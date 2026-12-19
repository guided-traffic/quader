#!/usr/bin/env bash
# Fills the read-only repository of sbt in the Maven client image (formats/maven.md R-MVN-031, Q-MVN-61, Q-MVN-62): what sbt 1 needs to
# boot, to load a build and to compile, document, publish and run a project of one Scala class, fetched once from Maven Central at the
# image's build. The Dockerfile runs it through fetch.sh:
#
#   sbt-repository.sh <sbt version> <repository>
#
# It runs what TestR_MVN_031_Sbt runs, against Maven Central alone (the repositories file with the override, as the setup writes it):
# `sbt publish` of a library to a folder and `sbt run` of a second project that depends on it. Coursier's cache of Maven Central is a
# Maven 2 layout; it becomes <repository>, without Coursier's own marks and checksum files (a file repository needs none), readable by
# every user and writable by none. The case names it in ~/.sbt/repositories before Quader, so sbt, Scala 2.12 and the compiler bridge come
# from the image and the case's own artifacts from Quader. The run's home, its projects and its temporary files are removed.
set -euo pipefail
version="$1" repository="$2"
work="$(mktemp -d)"
trap 'rm -rf "${work:?}"' EXIT
h="$work/home" p="$work/projects"
mkdir -p "$h/tmp" "$h/.sbt" "$h/.config/sbt" "$p/lib/project" "$p/lib/src/main/scala" "$p/use/project" "$p/use/src/main/scala"
printf '[repositories]\n  local\n  published: file://%s/published/\n  maven-central: https://repo1.maven.org/maven2/\n' "$p" >"$h/.sbt/repositories"
echo -Dsbt.override.build.repos=true >"$h/.config/sbt/sbtopts"
for d in lib use; do echo "sbt.version=$version" >"$p/$d/project/build.properties"; done
printf 'organization := "org.e2e"\nversion := "0.1.0-SNAPSHOT"\nCompile / doc / sources := Seq.empty\npublishTo := Some("published" at "file://%s/published/")\n' \
  "$p" >"$p/lib/build.sbt"
echo 'package org.e2e; object Lib { def build: String = "warm" }' >"$p/lib/src/main/scala/Lib.scala"
printf 'libraryDependencies += "org.e2e" %% "lib_2.12" %% "0.1.0-SNAPSHOT"\n' >"$p/use/build.sbt"
echo 'object Main extends App { println("lib build " + org.e2e.Lib.build) }' >"$p/use/src/main/scala/Main.scala"
export HOME="$h" JAVA_OPTS="-Duser.home=$h -Djava.io.tmpdir=$h/tmp"
(cd "$p/lib" && sbt -batch publish)
(cd "$p/use" && sbt -batch run) | tee "$work/run.log"
grep -qx 'lib build warm' "$work/run.log"

rm -rf "$repository"
mv "$h/.cache/coursier/v1/https/repo1.maven.org/maven2" "$repository"
find "$repository" -type f -name '.*' -delete
chmod -R a-w,a+rX "$repository"
