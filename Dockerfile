# the frame as a container: server only; open the screen in any browser.
#   docker run -d -p 8080:8080 -v frame-data:/data ghcr.io/pheadar/yet-another-pi-frame
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /frame .

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates tzdata \
 && rm -rf /var/lib/apt/lists/* && useradd -r -u 10001 frame && install -d -o frame /data
COPY --from=build /frame /usr/local/bin/frame
USER frame
VOLUME /data
EXPOSE 8080 8443
ENTRYPOINT ["frame", "-data", "/data", "-addr", ":8080"]
