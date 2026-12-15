# check=skip=InvalidDefaultArgInFrom
# The release image of quader (R-ARCH-003, R-HA-033): the Angular bundle embedded into a static
# binary, on a distroless base that runs as UID 65532. Its stages:
#
#   web         the Angular builds (build:embed) on the Node.js of web/.nvmrc, into internal/webui/dist, internal/bastion/gui/dist
#               and the documentation site's internal/manual/dist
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
# Grype, the default tool of the image scanning, is in this image as quader-grype, which the scanner pods of vuln-scanner-grype run
# (ADR-373). Trivy is not: the scanner pods of vuln-scanner-trivy copy it from its own image, TRIVY_IMAGE of tools/versions.env, with an
# init container of the chart (R-HA-070, ADR-229).
#
# The build arguments come from the pins: make image passes them, and build.yml reads the same
# files. NODE_VERSION is web/.nvmrc, GO_VERSION the go line of go.mod, RUNTIME_BASE_IMAGE
# tools/versions.env. VERSION, COMMIT and DATE set the version line the binary prints.
# No defaults on purpose: each version is read from its pin by make image and build.yml, so a missing
# build argument fails the build instead of picking a second copy of the pin.
# UI_BUNDLE_MARK=1 (make image-marked) builds the second UI bundle of the upgrade test across two bundles
# (R-HA-020, Q-HA-124): the same code under other hashed names. Release builds leave it empty.
# GO_TAGS=e2etestkeys (make image-e2e, make image-marked) builds the image of the end-to-end legs, whose database task trusts the tests'
# keys in place of ClamAV's (R-MAL-033); release builds (build.yml) never pass it, so its default stays empty.
ARG NODE_VERSION
ARG GO_VERSION
ARG RUNTIME_BASE_IMAGE

FROM --platform=$BUILDPLATFORM node:${NODE_VERSION}-alpine AS web
ARG UI_BUNDLE_MARK=
WORKDIR /src
# build:embed reads the target directories ../internal/webui/dist, ../internal/bastion/gui/dist and ../internal/manual/dist, which
# hold the committed placeholders.
COPY internal/webui/dist/ internal/webui/dist/
COPY internal/bastion/gui/dist/ internal/bastion/gui/dist/
COPY internal/manual/dist/ internal/manual/dist/
COPY web/ web/
WORKDIR /src/web
# --loglevel=http writes every fetch of npm ci into the build's log, so a package whose download failed is named there: an
# optional platform package that npm skips leaves the build to fail later with "Cannot find native binding" and nothing else.
RUN npm ci --loglevel=http && QUADER_UI_BUNDLE_MARK="$UI_BUNDLE_MARK" npm run build:embed

FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-alpine AS source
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
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-alpine AS grype-build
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

FROM ${RUNTIME_BASE_IMAGE}
COPY --from=build /out/quader /usr/local/bin/quader
COPY --from=grype-build /out/quader-grype /usr/local/bin/quader-grype
USER 65532:65532
EXPOSE 8080 8081
ENTRYPOINT ["/usr/local/bin/quader"]
