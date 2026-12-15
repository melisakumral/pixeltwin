# syntax=docker/dockerfile:1
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/pixeltwin ./cmd/pixeltwin

FROM alpine:3.25
RUN adduser -D -H -u 10001 pixeltwin
COPY --from=build /out/pixeltwin /usr/local/bin/pixeltwin
USER pixeltwin
EXPOSE 7979
# Inside the container the dashboard must listen on all interfaces; publish
# the port on the host loopback only (see deploy/docker-compose.yml).
# Mount a picture folder read-only at /pictures, or keep the demo default.
ENTRYPOINT ["pixeltwin"]
CMD ["serve", "-demo", "-addr", "0.0.0.0:7979", "-allow-remote"]
