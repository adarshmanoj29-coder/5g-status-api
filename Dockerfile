# Build stage: compile a static binary
FROM golang:1 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /5g-status-api .

# Run stage: tiny image, no shell, runs as non-root
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /5g-status-api /5g-status-api
EXPOSE 8081
ENTRYPOINT ["/5g-status-api"]
