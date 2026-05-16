FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/kizuna ./cmd/kizuna

FROM gcr.io/distroless/static-debian12
COPY --from=build /out/kizuna /usr/local/bin/kizuna
COPY configs/config.yaml /etc/kizuna/config.yaml
EXPOSE 8080 5353/udp 5353/tcp
ENTRYPOINT ["/usr/local/bin/kizuna","-config","/etc/kizuna/config.yaml"]
