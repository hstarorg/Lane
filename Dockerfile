# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM node:26-alpine AS web
WORKDIR /src/web
RUN npm i -g pnpm@12
COPY web/package.json web/pnpm-lock.yaml ./
RUN --mount=type=cache,target=/root/.local/share/pnpm/store pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS go
ARG TARGETOS TARGETARCH VERSION=dev
ARG KUBECTL_VERSION=v1.38.0
ARG KUBECTL_SHA256_AMD64=1926169e7cc6b4db41157ea544fb523ef2bf610602d2685839e5628fea9c6cdd
ARG KUBECTL_SHA256_ARM64=221b7e17e75568a6b65f8c73e8c2db5392784c0083328b83e9c80e603817eee0
RUN case "$TARGETARCH" in \
      amd64) EXPECTED_SHA="$KUBECTL_SHA256_AMD64" ;; \
      arm64) EXPECTED_SHA="$KUBECTL_SHA256_ARM64" ;; \
      *) echo "unsupported TARGETARCH: $TARGETARCH" >&2; exit 1 ;; \
    esac && \
    wget -qO /kubectl "https://dl.k8s.io/release/${KUBECTL_VERSION}/bin/linux/${TARGETARCH}/kubectl" && \
    echo "${EXPECTED_SHA}  /kubectl" | sha256sum -c - && \
    chmod 0755 /kubectl
WORKDIR /src
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -tags embed -trimpath -ldflags "-s -w -X 'main.version=$VERSION'" -o /lane ./cmd/lane

FROM gcr.io/distroless/static-debian12
COPY --from=docker:cli /usr/local/bin/docker /usr/local/bin/docker
COPY --from=docker:cli /usr/local/libexec/docker/cli-plugins/docker-compose /usr/local/libexec/docker/cli-plugins/docker-compose
COPY --from=go /kubectl /usr/local/bin/kubectl
COPY --from=go /lane /usr/local/bin/lane
WORKDIR /var/lib/lane
ENV HOME=/root LANE_ADDR=:80 LANE_ENV=prod LANE_DB=/var/lib/lane/lane.db
EXPOSE 80
ENTRYPOINT ["/usr/local/bin/lane"]
