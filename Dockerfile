FROM node:24.24.0-alpine AS web-deps
WORKDIR /src/web
COPY web/package.json web/package-lock.json web/.npmrc ./
RUN npm ci
COPY web/ ./

FROM web-deps AS web-test
CMD ["sh", "-c", "npm run typecheck && npm test"]

# make audit. It needs the network when it runs, not only when it is built.
FROM web-deps AS web-audit
CMD ["npm", "audit", "--audit-level=high"]

FROM web-deps AS web-build
RUN npm run build

FROM golang:1.26.12-alpine AS go-deps
WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal

# Only its promtool, for the test that the format of /metrics is valid.
FROM prom/prometheus:v3.17.0 AS promtool

# The race detector needs cgo and a C compiler, which the alpine image does not have.
FROM golang:1.26.12-bookworm AS go-test
WORKDIR /src
ENV CGO_ENABLED=1
COPY go.mod go.sum ./
RUN go mod download
COPY --from=promtool /bin/promtool /usr/local/bin/promtool
COPY cmd ./cmd
COPY internal ./internal
CMD ["sh", "-c", "go vet ./... && go test -race -parallel 16 ./..."]

FROM go-deps AS go-mutation
COPY --from=promtool /bin/promtool /usr/local/bin/promtool
COPY tools ./tools
RUN go vet ./tools/...
ENTRYPOINT ["go", "run", "./tools/mutation"]

FROM go-deps AS go-audit
RUN go install golang.org/x/vuln/cmd/govulncheck@v1.11.0
COPY tools ./tools
CMD ["govulncheck", "./..."]

FROM go-deps AS go-build
RUN go build -trimpath -o /out/api ./cmd/api
RUN go build -trimpath -o /out/mock-provider ./cmd/mock-provider
RUN go build -trimpath -o /out/worker ./cmd/worker

FROM alpine:3.25.1 AS mock-provider
COPY --from=go-build /out/mock-provider /app/mock-provider
USER nobody
EXPOSE 8080
ENTRYPOINT ["/app/mock-provider"]

FROM alpine:3.25.1 AS worker
COPY --from=go-build /out/worker /app/worker
USER nobody
ENTRYPOINT ["/app/worker"]

FROM alpine:3.25.1 AS api
COPY --from=go-build /out/api /app/api
COPY --from=web-build /src/web/dist /app/web
ENV STATIC_DIR=/app/web
USER nobody
EXPOSE 8080
ENTRYPOINT ["/app/api"]
