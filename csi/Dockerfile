# Build the heketi CSI driver image from the repository root:
#
#   docker build -t heketi-csi-driver:dev -f csi/Dockerfile .
#
FROM golang:1.26-alpine AS build

RUN apk add --no-cache git make

# override with --build-arg GOPROXY=... in restricted networks
ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=${GOPROXY}

WORKDIR /src
COPY . .
WORKDIR /src/csi
RUN go mod download && \
    cd cmd/heketi-csi-driver && \
    CGO_ENABLED=0 go build -trimpath -o /heketi-csi-driver

FROM rockylinux:9-minimal

RUN microdnf -y update && \
    microdnf -y install glusterfs-fuse ca-certificates && \
    microdnf -y remove runc containers-common || true && \
    microdnf clean all

COPY --from=build /heketi-csi-driver /usr/bin/heketi-csi-driver

ENTRYPOINT ["/usr/bin/heketi-csi-driver"]
