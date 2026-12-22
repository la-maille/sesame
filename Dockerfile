FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS TARGETARCH TARGETVARIANT VERSION
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY templates templates
# timetzdata: the image has no time zone files, and TZ needs them.
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOARM=${TARGETVARIANT#v} \
    go build -trimpath -tags timetzdata -ldflags "-s -w -X main.version=$VERSION" -o /out/sesame . \
    && install -d -m 700 /out/state/var/lib/sesame

FROM scratch
LABEL org.opencontainers.image.source=https://github.com/la-maille/sesame
LABEL org.opencontainers.image.description="A just-in-time IP allowlist for a reverse proxy"
LABEL org.opencontainers.image.licenses=AGPL-3.0-only
COPY --from=build /out/sesame /sesame
COPY --from=build --chown=65532:65532 /out/state/ /
COPY LICENSE /LICENSE
USER 65532:65532
VOLUME /var/lib/sesame
ENTRYPOINT ["/sesame"]
