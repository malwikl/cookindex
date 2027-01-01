# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM golang:1.27.5-trixie@sha256:0927a69e8e51ee2a7c8a9eebd81faf0dc9b363f3192a7e84f8c9b41635565f3c AS go-build
RUN apt-get update \
    && apt-get upgrade -y \
    && apt-get install -y --no-install-recommends openssh-client \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /src
COPY go.mod go.sum ./
ARG GOPRIVATE
RUN --mount=type=secret,id=go_netrc,target=/root/.netrc \
    --mount=type=secret,id=uikittest_key \
    --mount=type=bind,source=.github/actions/uikittest-access/known_hosts,target=/run/uikittest_known_hosts \
    if [ -f /run/secrets/uikittest_key ]; then \
        export GIT_CONFIG_COUNT=1 \
            GIT_CONFIG_KEY_0=url.ssh://git@github.com/malwikl/uikittest.insteadOf \
            GIT_CONFIG_VALUE_0=https://github.com/malwikl/uikittest \
            GIT_SSH_COMMAND="ssh -i /run/secrets/uikittest_key -o IdentitiesOnly=yes -o StrictHostKeyChecking=yes -o UserKnownHostsFile=/run/uikittest_known_hosts"; \
    fi \
    && go mod download
COPY cmd/ cmd/
COPY internal/ internal/
ARG TARGETOS
ARG TARGETARCH
ARG AUTHKIT_VERSION=latest
ARG BUILD_VERSION=dev
ARG BUILD_NUMBER=local
ARG BUILD_TIME
RUN build_time="${BUILD_TIME:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}" \
    && go get "github.com/malwikl/authkit@${AUTHKIT_VERSION}" \
    && uikittest_dir="$(go list -m -f '{{.Dir}}' github.com/malwikl/uikittest)" \
    && install -D -m 0644 "$uikittest_dir/LICENSE" /out/uikittest-LICENSE \
    && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
        -ldflags="-X github.com/malwikl/cookindex/internal/app.buildVersion=${BUILD_VERSION} -X github.com/malwikl/cookindex/internal/app.buildNumber=${BUILD_NUMBER} -X github.com/malwikl/cookindex/internal/app.buildTime=${build_time}" \
        -o /out/cookindex ./cmd/cookindex
FROM ghcr.io/linuxserver/baseimage-alpine:3.24@sha256:9422d2bfe642ec27ee974bf58add50e4b3b9b5d15eeb41af0844e3cbc3e8f3e3 AS python-base
# Require the Alpine fix for CVE-2026-154739 and CVE-2026-154740.
RUN apk upgrade --no-cache \
    && apk add --no-cache python3 'sqlite-libs>=3.54.1-r2'

FROM python-base AS python-build
COPY requirements.txt /tmp/
# Alpine v3.24's py3-pip is affected by GHSA-qwm4-qh6w-59xr.
# Bootstrap with the verified PyPI wheel only in this stage; the runtime gets no pip.
ADD --checksum=sha256:5a08f47025d7d2502ca1434017098ba9ad26ab253cbfde8065aa4accc0d22afb \
    https://files.pythonhosted.org/packages/81/58/267b69da183283de67d6f1567dca30b7725f556a5a96451a096e426097e4/pip-26.3.1-py3-none-any.whl /tmp/pip.whl
RUN python3 -m venv --without-pip /opt/venv \
    && PYTHONPATH=/tmp/pip.whl /opt/venv/bin/python -m pip install --no-cache-dir --only-binary=lxml -r /tmp/requirements.txt \
    && PYTHONPATH=/tmp/pip.whl /opt/venv/bin/python -m pip check \
    && /opt/venv/bin/python -I -c 'import importlib.util; assert importlib.util.find_spec("pip") is None'

FROM python-base
RUN install -d /data \
    && install -d -m 0750 -o 1000 -g 1000 /import
COPY --from=go-build --chown=0:0 --chmod=0555 /out/cookindex /usr/local/bin/cookindex
COPY --from=python-build /opt/venv /opt/venv
COPY LICENSE THIRD_PARTY_NOTICES.md requirements.txt /usr/share/doc/cookindex/
COPY --from=go-build /out/uikittest-LICENSE /usr/share/doc/cookindex/licenses/uikittest/LICENSE
COPY --from=go-build /src/go.mod /usr/share/doc/cookindex/
COPY licenses/ /usr/share/doc/cookindex/licenses/
COPY internal/app/web/epilogue-OFL.txt /usr/share/doc/cookindex/web/
COPY internal/app/web/pwa/BOOTSTRAP-LICENSE.txt /usr/share/doc/cookindex/web/pwa/
ENV RECIPE_SCRAPERS_PYTHON=/opt/venv/bin/python
ENV COOKINDEX_IMPORT_DIR=/import
EXPOSE 8080
COPY --chown=0:0 root/ /
ENV PUID=1000 PGID=1000 UMASK=027 TZ=UTC CHOWN_MODE=auto \
    APP_DATA_DIR=/data APP_CONFIG_DIR=/config S6_BEHAVIOUR_IF_STAGE2_FAILS=2 \
    S6_SERVICES_GRACETIME=20000
