FROM golang:1.26-bookworm AS build

WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/labproject ./cmd/labproject

FROM debian:bookworm-slim

RUN useradd -r -u 10001 -g nogroup appuser
WORKDIR /app
COPY --from=build /out/labproject /app/labproject
USER appuser

ENV HTTP_ADDR=:8080
EXPOSE 8080

ENTRYPOINT ["/app/labproject"]
