# The client image of the Maven e2e set (formats/maven.md R-MVN-019, R-MVN-026, R-MVN-031, Q-MVN-23, Q-MVN-61, Q-MVN-62): Eclipse Temurin's
# JDK 21 at its pinned digest with Maven, Gradle and sbt 1 of their pinned releases, each archive checked against its pinned checksum
# before it is unpacked, and the two Maven plugins the cases run (the deploy and the dependency plugin of their pins) fetched once from
# Maven Central into /opt/m2/repository, a local repository the cases only read: it is the tail of Maven's chained local repository
# (MAVEN_ARGS), so a case resolves the plugins from it and everything else from Quader alone. Gradle needs nothing fetched: its
# java-library and maven-publish plugins ship with it. sbt's own artifacts, Scala 2.12 and the compiler bridge are fetched once into
# /opt/sbt/repository (sbt-repository.sh), a Maven 2 layout the sbt case names in its repositories file before Quader. A test image, never
# pushed, built by test/e2e/mavenclients/build.sh and loaded into kind by deploy/dev/e2e.sh. Not baked in: the dev CA (the pod mounts it;
# the entrypoint writes the truststore JAVA_TOOL_OPTIONS of the pod names), the repository URLs and any credential (the tests write each
# case's settings.xml, Gradle builds and sbt files into a home of the case's own).
#
#   BASE_IMAGE                      E2E_MAVENCLIENTS_IMAGE of tools/versions.env
#   MAVEN_VERSION, MAVEN_SHA512     the Maven release under test and the SHA-512 of its apache-maven-<v>-bin.tar.gz
#   GRADLE_VERSION, GRADLE_SHA256   the Gradle release under test and the SHA-256 of its gradle-<v>-bin.zip
#   SBT_VERSION, SBT_SHA256         E2E_MAVENCLIENTS_SBT_VERSION and _SBT_SHA256: the sbt release under test and the SHA-256 of its sbt-<v>.tgz
#   DEPLOY_PLUGIN_VERSION, DEPENDENCY_PLUGIN_VERSION   E2E_MAVENCLIENTS_DEPLOY_PLUGIN_VERSION and _DEPENDENCY_PLUGIN_VERSION
#   --build-context fwd=<dir>   a directory with the static forwarder fwd-linux-<arch> (build.sh builds it)
#   --build-context ci=<dir>    .github/scripts/fetch.sh (build.sh copies it): every download runs through it, bounded per attempt and
#                         retried (docs/developer/e2e.md#the-images-of-a-ci-leg); mounted for the RUN alone, in no layer
ARG BASE_IMAGE
FROM ${BASE_IMAGE}
ARG TARGETARCH
ARG MAVEN_VERSION
ARG MAVEN_SHA512
ARG GRADLE_VERSION
ARG GRADLE_SHA256
ARG SBT_VERSION
ARG SBT_SHA256
ARG DEPLOY_PLUGIN_VERSION
ARG DEPENDENCY_PLUGIN_VERSION
# Maven's archive comes from Maven Central, which serves the bytes of the Apache distribution (the same SHA-512); Gradle's from its
# distribution site. The base has no unzip: the JDK's jar unpacks the zip and loses the mode, so the launcher is made executable again.
RUN --mount=type=bind,from=ci,target=/ci set -eu; \
    tmp="$(mktemp -d)"; \
    bash /ci/fetch.sh "Maven ${MAVEN_VERSION} from repo.maven.apache.org" 300 3 curl --fail --silent --show-error --location \
      --connect-timeout 10 --output "$tmp/maven.tar.gz" \
      "https://repo.maven.apache.org/maven2/org/apache/maven/apache-maven/${MAVEN_VERSION}/apache-maven-${MAVEN_VERSION}-bin.tar.gz"; \
    echo "${MAVEN_SHA512}  $tmp/maven.tar.gz" | sha512sum --check --strict -; \
    mkdir /opt/maven; tar -xzf "$tmp/maven.tar.gz" -C /opt/maven --strip-components=1; \
    bash /ci/fetch.sh "Gradle ${GRADLE_VERSION} from services.gradle.org" 600 3 curl --fail --silent --show-error --location \
      --connect-timeout 10 --output "$tmp/gradle.zip" "https://services.gradle.org/distributions/gradle-${GRADLE_VERSION}-bin.zip"; \
    echo "${GRADLE_SHA256}  $tmp/gradle.zip" | sha256sum --check --strict -; \
    (cd "$tmp" && jar xf gradle.zip); mv "$tmp/gradle-${GRADLE_VERSION}" /opt/gradle; chmod 0755 /opt/gradle/bin/gradle; \
    rm -rf "$tmp"; \
    ln -s /opt/maven/bin/mvn /usr/local/bin/mvn; ln -s /opt/gradle/bin/gradle /usr/local/bin/gradle; \
    mvn --version | grep -q "^Apache Maven ${MAVEN_VERSION} "; \
    GRADLE_USER_HOME="$(mktemp -d)" gradle --version | grep -q "^Gradle ${GRADLE_VERSION}$"
# A goal of each plugin by its full coordinates resolves the plugin and every dependency it runs with, as a case's run does; nothing asks
# a plugin group's document. The repository is made read-only for the cases.
RUN --mount=type=bind,from=ci,target=/ci set -eu; \
    bash /ci/fetch.sh "the deploy and dependency plugins from repo.maven.apache.org" 300 3 \
      mvn --batch-mode --no-transfer-progress --strict-checksums -Dmaven.repo.local=/opt/m2/repository \
        "org.apache.maven.plugins:maven-deploy-plugin:${DEPLOY_PLUGIN_VERSION}:help" \
        "org.apache.maven.plugins:maven-dependency-plugin:${DEPENDENCY_PLUGIN_VERSION}:help" >/dev/null; \
    test -d "/opt/m2/repository/org/apache/maven/plugins/maven-deploy-plugin/${DEPLOY_PLUGIN_VERSION}"; \
    test -d "/opt/m2/repository/org/apache/maven/plugins/maven-dependency-plugin/${DEPENDENCY_PLUGIN_VERSION}"; \
    chmod -R a-w /opt/m2; \
    useradd --uid 10001 --create-home --home-dir /home/quader --shell /usr/sbin/nologin quader
# sbt's release archive from GitHub (Q-MVN-62): its runner script `sbt`, which reads ~/.config/sbt/sbtopts where the setup writes the
# override, and its launcher, the bytes of Maven Central's sbt-launch; the native clients (sbtn) and the Windows files are left out.
RUN --mount=type=bind,from=ci,target=/ci set -eu; \
    tmp="$(mktemp -d)"; \
    bash /ci/fetch.sh "sbt ${SBT_VERSION} from github.com" 300 3 curl --fail --silent --show-error --location --connect-timeout 10 \
      --output "$tmp/sbt.tgz" "https://github.com/sbt/sbt/releases/download/v${SBT_VERSION}/sbt-${SBT_VERSION}.tgz"; \
    echo "${SBT_SHA256}  $tmp/sbt.tgz" | sha256sum --check --strict -; \
    mkdir /opt/sbt; tar -xzf "$tmp/sbt.tgz" -C /opt/sbt --strip-components=1 --no-same-owner sbt/bin/sbt sbt/bin/sbt-launch.jar \
      sbt/conf/sbtopts sbt/LICENSE sbt/NOTICE; \
    rm -rf "$tmp"; \
    ln -s /opt/sbt/bin/sbt /usr/local/bin/sbt; \
    test "$(sbt --script-version)" = "${SBT_VERSION}"
# One publish and one run of a project of one class fetch what sbt needs into its read-only repository; a failed attempt starts afresh.
RUN --mount=type=bind,from=ci,target=/ci --mount=type=bind,source=sbt-repository.sh,target=/sbt-repository.sh set -eu; \
    bash /ci/fetch.sh "sbt ${SBT_VERSION}, Scala and the compiler bridge from repo1.maven.org" 600 3 \
      bash /sbt-repository.sh "${SBT_VERSION}" /opt/sbt/repository; \
    test -f "/opt/sbt/repository/org/scala-sbt/sbt/${SBT_VERSION}/sbt-${SBT_VERSION}.jar"
COPY --from=fwd fwd-linux-${TARGETARCH} /usr/local/bin/fwd
COPY entrypoint.sh /usr/local/bin/quader-entrypoint.sh
# Every mvn of a case runs in batch mode, without transfer lines, with the image's plugins as the tail of its local repository; its own
# local repository is ~/.m2/repository of the case's home.
ENV MAVEN_ARGS="--batch-mode --no-transfer-progress -Dmaven.repo.local.tail=/opt/m2/repository"
USER 10001:10001
ENTRYPOINT ["/usr/local/bin/quader-entrypoint.sh"]
