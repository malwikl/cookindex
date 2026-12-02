# syntax=docker/dockerfile:1
FROM golang:1.27-trixie AS go-build
RUN apt-get update \
    && apt-get upgrade -y \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /src
COPY go.mod go.sum ./
COPY cmd/ cmd/
COPY internal/ internal/
ARG AUTHKIT_VERSION=latest
ARG BUILD_VERSION=dev
ARG BUILD_NUMBER=local
ARG BUILD_TIME
RUN build_time="${BUILD_TIME:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}" \
    && go get "github.com/malwikl/authkit@${AUTHKIT_VERSION}" \
    && CGO_ENABLED=0 go build -trimpath \
        -ldflags="-X github.com/malwikl/cookindex/internal/app.buildVersion=${BUILD_VERSION} -X github.com/malwikl/cookindex/internal/app.buildNumber=${BUILD_NUMBER} -X github.com/malwikl/cookindex/internal/app.buildTime=${build_time}" \
        -o /out/cookindex ./cmd/cookindex

FROM python:3.13-slim-trixie AS python-base
RUN apt-get update \
    && apt-get upgrade -y \
    && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/*

FROM python-base AS python-build
COPY requirements.txt /tmp/
RUN python -m venv /opt/venv \
    && /opt/venv/bin/pip install --no-cache-dir --only-binary=lxml \
        -r /tmp/requirements.txt \
    && /opt/venv/bin/pip check

FROM python-base
RUN install -d -o 10001 -g 10001 /data /import
COPY --from=go-build /out/cookindex /usr/local/bin/cookindex
COPY --from=python-build /opt/venv /opt/venv
COPY LICENSE THIRD_PARTY_NOTICES.md requirements.txt /usr/share/doc/cookindex/
COPY --from=go-build /src/go.mod /usr/share/doc/cookindex/
COPY licenses/ /usr/share/doc/cookindex/licenses/
COPY internal/app/web/epilogue-OFL.txt /usr/share/doc/cookindex/web/
COPY internal/app/web/pwa/BOOTSTRAP-LICENSE.txt /usr/share/doc/cookindex/web/pwa/
ENV RECIPE_SCRAPERS_PYTHON=/opt/venv/bin/python
ENV COOKINDEX_IMPORT_DIR=/import
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/cookindex"]
CMD ["-addr", "0.0.0.0:8080", "-db", "/data/recipes.db"]
