FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
ARG GOPROXY=https://goproxy.cn,direct
RUN go mod download -x
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app ./cmd/app

FROM alpine:3.22
RUN apk add --no-cache ca-certificates
WORKDIR /srv
COPY --from=build /out/app /srv/app
COPY configs/config.yaml /srv/configs/config.yaml
ENV XH_ENV=production
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/srv/app"]
