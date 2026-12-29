FROM golang:1.26.12-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go mod tidy && go mod download && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/lapsesense-ingestor ./cmd/ingestor

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=build /out/lapsesense-ingestor /app/lapsesense-ingestor
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/app/lapsesense-ingestor"]
