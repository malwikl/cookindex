# syntax=docker/dockerfile:1
FROM golang:1.26-trixie AS go-build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go recipe_scraper.py ./
COPY web/ web/
RUN CGO_ENABLED=0 go build -trimpath -o /out/myrecipes .

FROM python:3.13-slim-trixie AS python-build
RUN apt-get update \
    && apt-get install -y --no-install-recommends gcc libc6-dev libxml2-dev libxslt1-dev zlib1g-dev \
    && rm -rf /var/lib/apt/lists/*
COPY requirements.txt requirements.lock /tmp/
# Link lxml to Debian's XML libraries instead of bundling the libraries from a wheel.
RUN python -m venv /opt/venv \
    && /opt/venv/bin/pip install --no-cache-dir --no-binary=lxml \
        -r /tmp/requirements.txt -c /tmp/requirements.lock \
    && /opt/venv/bin/pip check

FROM python:3.13-slim-trixie
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates libxml2 libxslt1.1 \
    && rm -rf /var/lib/apt/lists/* \
    && install -d -o 10001 -g 10001 /data
COPY --from=go-build /out/myrecipes /usr/local/bin/myrecipes
COPY --from=python-build /opt/venv /opt/venv
COPY LICENSE THIRD_PARTY_NOTICES.md go.mod requirements.lock /usr/share/doc/myrecipes/
COPY licenses/ /usr/share/doc/myrecipes/licenses/
COPY web/epilogue-OFL.txt /usr/share/doc/myrecipes/web/
COPY web/pwa/BOOTSTRAP-LICENSE.txt /usr/share/doc/myrecipes/web/pwa/
ENV RECIPE_SCRAPERS_PYTHON=/opt/venv/bin/python
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/myrecipes"]
CMD ["-addr", "0.0.0.0:8080", "-db", "/data/recipes.db"]
