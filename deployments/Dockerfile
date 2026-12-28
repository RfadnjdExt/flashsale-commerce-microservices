FROM golang:1.26-alpine AS build
ARG SERVICE
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY pkg ./pkg
COPY services ./services
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /app ./services/${SERVICE}/cmd/server

FROM alpine:3.22
RUN adduser -D -u 10001 app
COPY --from=build /app /app
USER app
ENTRYPOINT ["/app"]
