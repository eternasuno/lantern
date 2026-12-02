FROM --platform=$BUILDPLATFORM node:26-alpine AS web-build
WORKDIR /src/web
RUN npm install -g pnpm@12.9.0
COPY web/package.json web/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS go-build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY web/embed.go ./web/embed.go
COPY --from=web-build /src/web/dist ./web/dist
RUN mkdir -m 0700 -p /empty-data && chown 65532:65532 /empty-data
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/lantern ./cmd/lantern

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=go-build /out/lantern /lantern
COPY --from=go-build --chown=65532:65532 --chmod=0700 /empty-data /data
ENV PORT=8080 DATA_DIR=/data
EXPOSE 8080
ENTRYPOINT ["/lantern"]
