# Build in the cloud with:  az acr build -r <registry> -t biomarkly:<tag> .
FROM golang:1.24-alpine AS build
ENV GOTOOLCHAIN=auto CGO_ENABLED=0
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN go build -trimpath -ldflags="-s -w" -o /out/biomarkly ./cmd/biomarkly

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/biomarkly /biomarkly
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/biomarkly"]
