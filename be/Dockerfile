# One image with every service binary; compose picks the binary via entrypoint.
# Building them in one stage shares the module and build caches (and avoids 6 parallel go builds).
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    for s in gateway auth event order payment notification analytics; do \
      CGO_ENABLED=0 go build -p 4 -trimpath -ldflags="-s -w" -o /out/$s ./$s/cmd/server || exit 1; \
    done && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/replay-dlq ./pkg/cmd/replay-dlq

FROM gcr.io/distroless/static-debian12
COPY --from=build /out/ /bin/
EXPOSE 8080
