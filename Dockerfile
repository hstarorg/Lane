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
WORKDIR /src
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -tags embed -trimpath -ldflags "-s -w -X 'main.version=$VERSION'" -o /lane ./cmd/lane

FROM gcr.io/distroless/static-debian12
ARG TARGETARCH KUBECTL_VERSION=v1.38.0
COPY --from=docker:cli /usr/local/bin/docker /usr/local/bin/docker
COPY --from=docker:cli /usr/local/libexec/docker/cli-plugins/docker-compose /usr/local/libexec/docker/cli-plugins/docker-compose
ADD --chmod=755 https://dl.k8s.io/release/${KUBECTL_VERSION}/bin/linux/${TARGETARCH}/kubectl /usr/local/bin/kubectl
COPY --from=go /lane /usr/local/bin/lane
WORKDIR /var/lib/lane
ENV HOME=/root LANE_ADDR=:80 LANE_ENV=prod LANE_DB=/var/lib/lane/lane.db
EXPOSE 80
ENTRYPOINT ["/usr/local/bin/lane"]
