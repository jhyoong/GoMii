# GoMii with gohome and the tools the agent needs. See "Deploy" in README.md.
# Build it with `make image`.

# The gohome version is pinned: GoMii needs one with control mode, protocol 1.
ARG GOHOME_IMAGE=jhyoong/gohome:v1.0.0-dev6

FROM node:22-trixie-slim AS node

FROM node AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.26.12-trixie AS go
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist web/dist
RUN CGO_ENABLED=0 go build -o /gomii ./cmd/gomii

FROM ${GOHOME_IMAGE} AS final
# More Debian packages for the agent. It is not root, so it cannot install any.
ARG EXTRA_PACKAGES=""
# gcc is for `go test -race`, procps for the clean stop.
RUN apt-get update \
 && apt-get install -y --no-install-recommends make gcc libc6-dev procps ${EXTRA_PACKAGES} \
 && rm -rf /var/lib/apt/lists/*
COPY --from=go /usr/local/go /usr/local/go
COPY --from=node /usr/local/bin/node /usr/local/bin/node
COPY --from=node /usr/local/lib/node_modules /usr/local/lib/node_modules
RUN ln -s ../lib/node_modules/npm/bin/npm-cli.js /usr/local/bin/npm \
 && ln -s ../lib/node_modules/npm/bin/npx-cli.js /usr/local/bin/npx \
 && useradd --uid 1000 --create-home --shell /bin/bash gomii
# A new volume for the sessions copies this folder. Any user id may write to it.
RUN install -d -o gomii -g gomii /home/gomii/.gohome \
 && install -d -o gomii -g gomii -m 777 /home/gomii/.gohome/sessions
ENV PATH=/usr/local/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin \
    HOME=/home/gomii \
    GOMII_CONTAINER=1
COPY --chmod=755 docker/run.sh /usr/local/bin/gomii-run
COPY --from=go /gomii /usr/local/bin/gomii
WORKDIR /home/gomii
USER gomii
ENTRYPOINT ["gomii-run"]

# The source and its tests, for `make test-container`.
FROM final AS test
WORKDIR /src
COPY --chown=gomii:gomii . .
COPY --from=web --chown=gomii:gomii /src/web/node_modules web/node_modules
COPY --from=web --chown=gomii:gomii /src/web/dist web/dist
ENTRYPOINT []

# What a build without --target makes.
FROM final
