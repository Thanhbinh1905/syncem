FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /syncem ./cmd/syncem
# Named volumes copy these folders, ownership included, so the non-root user can write.
RUN mkdir -p /out/data /out/state

FROM scratch
COPY --from=build /syncem /syncem
COPY --from=build --chown=1000:1000 /out/ /
USER 1000:1000
ENV SYNCEM_ROOT=/data SYNCEM_STATE_DIR=/state SYNCEM_ADDR=:7460
VOLUME ["/data", "/state"]
EXPOSE 7460
ENTRYPOINT ["/syncem"]
CMD ["serve"]
