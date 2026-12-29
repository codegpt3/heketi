# Multi-stage build for the heketi server and cli.
#
# Build the image from the repository root:
#
#   docker build -t heketi/heketi:dev -f extras/docker/fromsource/Dockerfile .
#

FROM golang:1.26-alpine AS build

RUN apk add --no-cache make

WORKDIR /src
COPY . .
RUN make

FROM alpine:3.21

RUN apk upgrade --no-cache && \
    apk add --no-cache bash ca-certificates curl && \
    mkdir -p /etc/heketi /var/lib/heketi

COPY --from=build /src/heketi /usr/bin/heketi
COPY --from=build /src/client/cli/go/heketi-cli /usr/bin/heketi-cli
COPY extras/container/heketi-start.sh /usr/bin/heketi-start.sh
COPY extras/container/heketi.json /etc/heketi/heketi.json
RUN chmod +x /usr/bin/heketi-start.sh

VOLUME /etc/heketi /var/lib/heketi
EXPOSE 8080
ENTRYPOINT ["/usr/bin/heketi-start.sh"]
