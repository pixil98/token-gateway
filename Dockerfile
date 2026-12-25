# Build stage
FROM golang:1.27-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/token-gateway ./cmd/token-gateway

# Runtime stage: no shell or package manager, since the gateway holds a key
# that mints tokens the service behind it trusts. Runs as the image's nonroot
# user.
FROM gcr.io/distroless/static-debian13:nonroot

COPY --from=build /out/token-gateway /token-gateway

EXPOSE 8081

ENTRYPOINT ["/token-gateway"]
