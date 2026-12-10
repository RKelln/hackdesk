# hackdesk as one small image. Build:  docker build -t hackdesk .
# Run (see deploy/README.md for the full setup behind a TLS proxy):
#   docker run -p 127.0.0.1:8080:8080 -v ./config:/config:ro -v hackdesk-data:/data \
#     -e HACKDESK_STAFF_PASSPHRASE=... -e HACKDESK_HOSTS=checkin.example.org hackdesk
FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /hackdesk ./cmd/hackdesk && mkdir /data-empty

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /hackdesk /hackdesk
# A new named volume copies this folder, so the non-root user can write to it.
COPY --from=build --chown=nonroot:nonroot /data-empty /data
# /config holds event.json, roster.json, teams.json (read only). /data holds the check-in log.
VOLUME ["/data"]
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/hackdesk", "serve", "--listen", "0.0.0.0:8080", "--event", "/config/event.json", "--roster", "/config/roster.json", "--teams", "/config/teams.json", "--data", "/data"]
