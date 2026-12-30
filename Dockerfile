FROM golang:1.27.5 AS build
WORKDIR /src
COPY . .
RUN go mod tidy && go generate ./... && CGO_ENABLED=0 go build -o /app/host ./cmd/host && CGO_ENABLED=0 go build -o /app/migrate ./cmd/migrate

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /app/host /app/host
COPY --from=build /app/migrate /app/migrate
USER 65532:65532
ENTRYPOINT ["/app/host"]
