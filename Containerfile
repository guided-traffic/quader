# check=skip=InvalidDefaultArgInFrom
# The release image of quader (R-ARCH-003, R-HA-033): the Angular bundle embedded into a static
# binary, on a distroless base that runs as UID 65532. Its stages:
#
#   web         the Angular builds (build:embed) on the Node.js of web/.nvmrc and with the settings of the job web, which gates the
#               release, into internal/webui/dist, internal/bastion/gui/dist and the documentation site's internal/manual/dist
#   source      the module and the sources with the builds of web, on the Go of go.mod
#   build       the Go binary, cross-compiled for TARGETOS/TARGETARCH on the build platform, so that no
#               emulation is needed for the other architecture (CGO_ENABLED=0)
#   docs-build  the binary quader-docs of the public documentation site (R-ARCH-039), cross-compiled the same way
#   docs        the image guidedtraffic/quader-docs (--target docs): the same distroless base, quader-docs and nothing else
#   bastion-build  the Bastion's own binary quader-bastion (R-BAS-001, Q-BAS-22), cross-compiled the same way
#   bastion     the image guidedtraffic/quader-bastion (--target bastion): the same distroless base, quader-bastion and nothing else
#   grype-build the image scanning's analyser quader-grype (cmd/quader-grype, R-VULN-057, ADR-373): Syft's and Grype's libraries in a
#               module of their own, cross-compiled the same way
#   final       the distroless base of RUNTIME_BASE_IMAGE (tools/versions.env), the binary, quader-grype and nothing else; the default
#               target
#
# The docs search (R-AGENT-016, R-AGENT-017; docs/developer/docs-search.md) has stages of its own, none of which needs the web build:
#
#   docs-search-source    the module and the sources of the docs search's packages and the manual, on the Go of go.mod
#   docs-search-model     the embedding model's files as internal/docssearch/granite/model.sums pins them, downloaded at its revision and
#                         checked against their SHA-256
#   docs-search-build     quader-docs-search for TARGETOS/TARGETARCH, GOEXPERIMENT=simd and the tag NODOWNLOAD (no hugot downloader)
#   docs-search-indexer   quader-docs-search for the build platform without commit and date, and the model's SPDX document
#   docs-search-program   the distroless base and the binary: what the job container-scan scans before a release
#   docs-search           the image guidedtraffic/quader-docs-search (--target docs-search): docs-search-program, the model and its SPDX
#                         document, which the SBOM generator reads into the image's SBOM
#   docs-search-index     the index build, once per build on the build platform: PostgreSQL with pgvector (DOCS_SEARCH_POSTGRES_IMAGE),
#                         `quader-docs-search index` over the manual the binary embeds, the data directory frozen and read-only
#   docs-search-evaluator hack/docs-search-eval for the build platform
#   docs-search-eval      the nightly's check (--target docs-search-eval, make docs-search-check): the card and the product's ranking of
#                         the measurement's questions against hit@5 floors, on the index above; no release builds it
#   docs-search-postgres  the image guidedtraffic/quader-docs-search-postgres (--target docs-search-postgres): that PostgreSQL and the
#                         index's data directory; both platforms take the one directory the build platform wrote
#
# Grype, the default tool of the image scanning, is in this image as quader-grype, which the scanner pods of vuln-scanner-grype run
# (ADR-373). Trivy is not: the scanner pods of vuln-scanner-trivy copy it from its own image, TRIVY_IMAGE of tools/versions.env, with an
# init container of the chart (R-HA-070, ADR-229).
#
# The build arguments come from the pins of tools/versions.env, which make image and build.yml read: NODE_BUILD_IMAGE,
# GO_BUILD_IMAGE and RUNTIME_BASE_IMAGE, each a tag and a digest (Q-ARCH-1680; Node.js on glibc, Q-ARCH-5540). VERSION, COMMIT and DATE
# set the version line the binary prints. No defaults on purpose: a missing build argument fails the build instead of picking a second copy of the pin.
# UI_BUNDLE_MARK=1 (make image-marked) builds the second UI bundle of the upgrade test across two bundles
# (R-HA-020, Q-HA-124): the same code under other hashed names. Release builds leave it empty.
# GO_TAGS=e2etestkeys (make image-e2e, make image-marked) builds the image of the end-to-end legs, whose database task trusts the tests'
# keys in place of ClamAV's (R-MAL-033); release builds (build.yml) never pass it, so its default stays empty.
ARG NODE_BUILD_IMAGE
ARG GO_BUILD_IMAGE
ARG RUNTIME_BASE_IMAGE
# The docs search's database base (tools/versions.env), read by the stages docs-search-index and docs-search-postgres alone. BuildKit
# refuses a blank base in any stage of the file, so its default is a name no registry serves: the other targets build without it, and
# a docs search build without the pin fails on that name instead of picking a second copy of it.
ARG DOCS_SEARCH_POSTGRES_IMAGE=docs-search-postgres-image-is-a-build-argument

FROM --platform=$BUILDPLATFORM ${NODE_BUILD_IMAGE} AS web
ARG UI_BUNDLE_MARK=
# As the job web builds the same bundle (Q-ARCH-5540): CI=true keeps Angular's persistent build cache out of a layer nobody reads again,
# and the pipeline's bound of the workers (release.yml) does not reach a build container by itself.
ENV CI=true NG_BUILD_MAX_WORKERS=8
WORKDIR /src
# build:embed reads the target directories ../internal/webui/dist, ../internal/bastion/gui/dist and ../internal/manual/dist, which
# hold the committed placeholders.
COPY internal/webui/dist/ internal/webui/dist/
COPY internal/bastion/gui/dist/ internal/bastion/gui/dist/
COPY internal/manual/dist/ internal/manual/dist/
# A file outside web/ that the UI imports is copied by name (R-ARCH-003): the screen "Explain a path" imports the server's table of
# each format's example (R-REPO-019).
COPY internal/api/v1/explain_examples.json internal/api/v1/explain_examples.json
COPY web/ web/
WORKDIR /src/web
# npm ci skips an optional package whose download breaks off, says nothing and exits 0; the bundler's native module is one. So an attempt
# counts only when installed-packages.mjs finds every package the lock file names for this platform. The install alone is tried again, never
# the build (Q-ARCH-5540). It is fetch.sh's rule in a loop of its own, since .github is not in this build's context (Q-ARCH-639).
RUN for n in 1 2 3; do \
      timeout -k 10 300 npm ci --loglevel=http && node scripts/installed-packages.mjs && exit 0; \
      echo "npm ci, attempt $n of 3 failed" >&2; sleep 10; \
    done; exit 1
RUN QUADER_UI_BUNDLE_MARK="$UI_BUNDLE_MARK" npm run build:embed

# The go command starts as many workers as it sees cores, and a build's container sees all of the node's, not the settings of the job
# that started it. So the stages that compile Go, or the stage they are built from, set the number (make image passes LOCAL_CORES).
FROM --platform=$BUILDPLATFORM ${GO_BUILD_IMAGE} AS source
ARG GO_BUILD_WORKERS=8
ENV GOMAXPROCS=${GO_BUILD_WORKERS}
WORKDIR /src
COPY go.mod go.sum ./
# A module proxy that closes one connection (release v0.305.0, run 49448979550: proxy.golang.org sent GOAWAY while go-rpmdb was
# read) fails a release that a second try passes: the download is tried three times, ten seconds apart.
RUN for _ in 1 2 3; do go mod download && exit 0; sleep 10; done; exit 1
COPY . .
COPY --from=web /src/internal/webui/dist/ internal/webui/dist/
COPY --from=web /src/internal/bastion/gui/dist/ internal/bastion/gui/dist/
COPY --from=web /src/internal/manual/dist/ internal/manual/dist/

FROM source AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=unknown
ARG DATE=unknown
ARG GO_TAGS=
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -buildvcs=false -tags "${GO_TAGS}" \
      -ldflags "-s -w \
        -X github.com/guided-traffic/quader/internal/buildinfo.version=${VERSION} \
        -X github.com/guided-traffic/quader/internal/buildinfo.commit=${COMMIT} \
        -X github.com/guided-traffic/quader/internal/buildinfo.date=${DATE}" \
      -o /out/quader ./cmd/quader

# The module of quader-grype is its own (cmd/quader-grype/go.mod): its dependencies never reach Quader's binary, and its download is a
# layer of its own that a change of Quader's sources does not invalidate.
FROM --platform=$BUILDPLATFORM ${GO_BUILD_IMAGE} AS grype-build
ARG GO_BUILD_WORKERS=8
ENV GOMAXPROCS=${GO_BUILD_WORKERS}
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src/cmd/quader-grype
COPY cmd/quader-grype/go.mod cmd/quader-grype/go.sum ./
RUN for _ in 1 2 3; do go mod download && exit 0; sleep 10; done; exit 1
COPY cmd/quader-grype/ ./
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -buildvcs=false -ldflags "-s -w" -o /out/quader-grype .

FROM source AS docs-build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=unknown
ARG DATE=unknown
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -buildvcs=false \
      -ldflags "-s -w \
        -X github.com/guided-traffic/quader/internal/buildinfo.version=${VERSION} \
        -X github.com/guided-traffic/quader/internal/buildinfo.commit=${COMMIT} \
        -X github.com/guided-traffic/quader/internal/buildinfo.date=${DATE}" \
      -o /out/quader-docs ./cmd/quader-docs

# The public documentation site (R-ARCH-039): one binary that serves the release's pages, 8443 with TLS, 8081 the probes.
FROM ${RUNTIME_BASE_IMAGE} AS docs
COPY --from=docs-build /out/quader-docs /usr/local/bin/quader-docs
USER 65532:65532
EXPOSE 8443 8081
ENTRYPOINT ["/usr/local/bin/quader-docs"]

FROM source AS bastion-build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=unknown
ARG DATE=unknown
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -buildvcs=false \
      -ldflags "-s -w \
        -X github.com/guided-traffic/quader/internal/buildinfo.version=${VERSION} \
        -X github.com/guided-traffic/quader/internal/buildinfo.commit=${COMMIT} \
        -X github.com/guided-traffic/quader/internal/buildinfo.date=${DATE}" \
      -o /out/quader-bastion ./cmd/quader-bastion

# The Bastion (R-BAS-001): one binary that serves the Bastion's routes, 8443 with TLS, 8081 the probes and the metrics. The chart
# quader-bastion runs it with no arguments; its configuration is the chart's file at config.DefaultFile.
FROM ${RUNTIME_BASE_IMAGE} AS bastion
COPY --from=bastion-build /out/quader-bastion /usr/local/bin/quader-bastion
USER 65532:65532
EXPOSE 8443 8081
ENTRYPOINT ["/usr/local/bin/quader-bastion"]

# Only the packages the docs search's three programs build from (go list -deps of cmd/quader-docs-search, tools/model-spdx and
# hack/docs-search-eval), the manual among them: a change anywhere else keeps the cached index. ciworkflows'
# TestR_AGENT_016_TheIndexSourceCopiesEveryPackageItBuilds fails when a package joins the closure and is not copied here.
FROM --platform=$BUILDPLATFORM ${GO_BUILD_IMAGE} AS docs-search-source
ARG GO_BUILD_WORKERS=8
ENV GOMAXPROCS=${GO_BUILD_WORKERS}
WORKDIR /src
COPY go.mod go.sum ./
RUN for _ in 1 2 3; do go mod download && exit 0; sleep 10; done; exit 1
COPY cmd/quader-docs-search cmd/quader-docs-search
COPY docs/manual docs/manual
COPY hack/docs-search-eval hack/docs-search-eval
COPY internal/bidi internal/bidi
COPY internal/buildinfo internal/buildinfo
COPY internal/clientnet internal/clientnet
COPY internal/docssearch internal/docssearch
COPY internal/manual internal/manual
COPY internal/packages/readme internal/packages/readme
COPY internal/panics internal/panics
COPY internal/tlsfiles internal/tlsfiles
COPY tools/model-spdx tools/model-spdx

# The model's files at the pinned revision, each tried three times, then every one checked against its SHA-256; a file the pin does not
# name is never fetched. Nothing of them runs here: the binary reads them as data.
FROM --platform=$BUILDPLATFORM ${GO_BUILD_IMAGE} AS docs-search-model
COPY internal/docssearch/granite/model.sums /model.sums
RUN set -eu; \
    repo="$(sed -n 's/^repository //p' /model.sums)"; rev="$(sed -n 's/^revision //p' /model.sums)"; \
    grep -E '^[0-9a-f]{64}  [A-Za-z0-9_./-]+$' /model.sums > /tmp/sums; \
    while read -r _ path; do \
      mkdir -p "/model/$(dirname "$path")"; \
      ok=""; for _ in 1 2 3; do wget -q -O "/model/$path" "https://huggingface.co/$repo/resolve/$rev/$path" && ok=1 && break; sleep 10; done; \
      [ -n "$ok" ] || { echo "the model's file $path could not be downloaded" >&2; exit 1; }; \
    done < /tmp/sums; \
    cd /model && sha256sum -c /tmp/sums

FROM docs-search-source AS docs-search-build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=unknown
ARG DATE=unknown
RUN GOEXPERIMENT=simd CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -buildvcs=false -tags NODOWNLOAD \
      -ldflags "-s -w \
        -X github.com/guided-traffic/quader/internal/buildinfo.version=${VERSION} \
        -X github.com/guided-traffic/quader/internal/buildinfo.commit=${COMMIT} \
        -X github.com/guided-traffic/quader/internal/buildinfo.date=${DATE}" \
      -o /out/quader-docs-search ./cmd/quader-docs-search

# quader-docs-search for the build platform, and the model's SPDX document dated with the build's commit time (tools/model-spdx; DATE
# must be RFC 3339, as make and build.yml pass it), from the same build cache. The indexer carries the version and no commit or date:
# nothing of either reaches the index (it records the version of --version), so a commit that changes neither the manual nor the
# copied packages builds the same binary and keeps the index of docs-search-index cached. The binary is built before ARG COMMIT and
# ARG DATE are declared, which would otherwise make every commit run it again.
FROM docs-search-source AS docs-search-indexer
ARG BUILDOS
ARG BUILDARCH
ARG VERSION=dev
RUN GOEXPERIMENT=simd CGO_ENABLED=0 GOOS=$BUILDOS GOARCH=$BUILDARCH go build -trimpath -buildvcs=false -tags NODOWNLOAD \
      -ldflags "-s -w -X github.com/guided-traffic/quader/internal/buildinfo.version=${VERSION}" \
      -o /out/quader-docs-search ./cmd/quader-docs-search
ARG DATE=unknown
RUN GOEXPERIMENT=simd CGO_ENABLED=0 go run -trimpath -buildvcs=false -tags NODOWNLOAD ./tools/model-spdx -created "$DATE" > /out/model.spdx.json

# The docs search (R-AGENT-017): the binary and the model's files, 8443 with TLS, 8081 the probes; `serve` by default. model.spdx.json
# names the model (repository, revision, licence, the files' SHA-256); the SBOM generator's syft reads it into the image's SBOM.
FROM ${RUNTIME_BASE_IMAGE} AS docs-search-program
COPY --from=docs-search-build /out/quader-docs-search /usr/local/bin/quader-docs-search
USER 65532:65532
EXPOSE 8443 8081
ENTRYPOINT ["/usr/local/bin/quader-docs-search"]
CMD ["serve"]

# Data alone, so that what container-scan read in docs-search-program holds for the released image.
FROM docs-search-program AS docs-search
COPY --from=docs-search-model /model /usr/share/quader-docs-search/model
COPY --from=docs-search-indexer /out/model.spdx.json /usr/share/quader-docs-search/model.spdx.json

# The index build (R-AGENT-016), on the build platform once for every platform: a cluster of the C locale (its text ordering is the
# same on every architecture), the index written by `quader-docs-search index` after the model's card check, every row frozen, and the
# settings of a read-only pod: no TCP listener, every transaction read-only, the role quader_docs_search alone over the socket.
FROM --platform=$BUILDPLATFORM ${DOCS_SEARCH_POSTGRES_IMAGE} AS docs-search-index
ARG VERSION=dev
COPY --from=docs-search-indexer /out/quader-docs-search /usr/local/bin/quader-docs-search
COPY --from=docs-search-model /model /usr/share/quader-docs-search/model
RUN install -d -o postgres -g postgres -m 0700 /index
USER postgres
RUN set -eu; \
    initdb -D /index/pgdata --encoding=UTF8 --locale=C --auth-local=trust --auth-host=reject >/dev/null; \
    pg_ctl -D /index/pgdata -o "-c listen_addresses='' -c unix_socket_directories=/tmp" -w start >/dev/null; \
    createdb -h /tmp quader_docs; \
    out="$(quader-docs-search index --database "host=/tmp dbname=quader_docs" --version "$VERSION")"; \
    [ -z "$out" ] || { printf '%s\n' "$out" >&2; echo "quader-docs-search index wrote to standard output" >&2; exit 1; }; \
    psql -h /tmp -d quader_docs -q -c "VACUUM (FREEZE, ANALYZE)" -c "ALTER SYSTEM SET listen_addresses = ''" \
      -c "ALTER SYSTEM SET default_transaction_read_only = on"; \
    pg_ctl -D /index/pgdata -m fast -w stop >/dev/null; \
    printf '%s\n' '# The docs search: its reader role over the Unix socket, nothing else (R-AGENT-019).' \
      'local quader_docs quader_docs_search trust' 'local all all reject' > /index/pgdata/pg_hba.conf

# The nightly's check of the index build (make docs-search-check; R-AGENT-016, R-AGENT-018): the index built above, read by the reader
# role over the socket as the product reads it, the model's card check, and the product's ranking of the questions of
# hack/docs-search-measure and hack/docs-search-eval against the hit@5 floors of DOCS_SEARCH_MIN_HIT5. Never part of a release.
FROM docs-search-source AS docs-search-evaluator
ARG BUILDOS
ARG BUILDARCH
RUN GOEXPERIMENT=simd CGO_ENABLED=0 GOOS=$BUILDOS GOARCH=$BUILDARCH go build -trimpath -buildvcs=false -tags NODOWNLOAD \
      -o /out/docs-search-eval ./hack/docs-search-eval

FROM docs-search-index AS docs-search-eval
ARG DOCS_SEARCH_MIN_HIT5="--min-hit5 semantic=0.93 --min-hit5 exact=0.91 --min-hit5 held-out=0.91"
COPY --from=docs-search-evaluator /out/docs-search-eval /usr/local/bin/docs-search-eval
COPY hack/docs-search-measure/questions.json /eval/hack/docs-search-measure/questions.json
COPY hack/docs-search-eval/*.json /eval/hack/docs-search-eval/
WORKDIR /eval
# $DOCS_SEARCH_MIN_HIT5 stays unquoted: it is a list of flags.
RUN set -eu; \
    pg_ctl -D /index/pgdata -o "-c unix_socket_directories=/tmp" -w start >/dev/null; \
    status=0; docs-search-eval --check --database "host=/tmp dbname=quader_docs user=quader_docs_search" \
      --model /usr/share/quader-docs-search/model $DOCS_SEARCH_MIN_HIT5 || status=$?; \
    pg_ctl -D /index/pgdata -m fast -w stop >/dev/null; \
    exit "$status"

# The docs search's database (R-AGENT-016): PostgreSQL with pgvector and the index's data directory, run as it stands by `postgres`;
# a pod with a read-only root copies the directory into a volume of its own first (R-AGENT-019).
FROM ${DOCS_SEARCH_POSTGRES_IMAGE} AS docs-search-postgres
COPY --from=docs-search-index --chown=postgres:postgres /index/pgdata /usr/share/quader-docs-search/pgdata
# COPY creates the directory itself with 0755; PostgreSQL starts only on a data directory of 0700 or 0750.
RUN chmod 0700 /usr/share/quader-docs-search/pgdata
ENV PGDATA=/usr/share/quader-docs-search/pgdata
USER postgres
ENTRYPOINT ["postgres"]

FROM ${RUNTIME_BASE_IMAGE}
COPY --from=build /out/quader /usr/local/bin/quader
COPY --from=grype-build /out/quader-grype /usr/local/bin/quader-grype
USER 65532:65532
EXPOSE 8080 8081
ENTRYPOINT ["/usr/local/bin/quader"]
