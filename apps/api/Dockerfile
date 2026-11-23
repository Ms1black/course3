FROM golang:1.24-alpine AS build
WORKDIR /src
COPY apps/api/go.* ./
RUN go mod download
COPY apps/api/ ./
RUN CGO_ENABLED=0 go build -trimpath -o /out/api ./cmd/api
FROM alpine:3.21
RUN apk add --no-cache ca-certificates wget poppler-utils && addgroup -S app && adduser -S app -G app
RUN mkdir -p /data/documents && chown -R app:app /data
WORKDIR /app
COPY --from=build /out/api ./api
COPY contracts/ ./contracts/
USER app
EXPOSE 8080
ENTRYPOINT ["./api"]
