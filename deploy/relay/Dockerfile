# Build only the relay. The fixed vendored modules preserve go.mod replacements;
# this target does not embed or download Warden virtual-machine images.
FROM golang:1.26.10-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY shared/go.mod ./shared/
COPY third_party ./third_party
COPY internal/relay ./internal/relay
COPY cmd/warden-relay ./cmd/warden-relay
RUN CGO_ENABLED=0 go build -mod=readonly -trimpath -ldflags="-s -w" -o /out/warden-relay ./cmd/warden-relay

FROM scratch
COPY --from=build /out/warden-relay /warden-relay
USER 65532:65532
EXPOSE 8787
ENTRYPOINT ["/warden-relay"]
