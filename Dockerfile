FROM golang:1.25 AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /bin/pvz-service ./cmd/pvz-service

FROM gcr.io/distroless/base-debian12
COPY --from=build /bin/pvz-service /pvz-service
COPY --from=build /app/migrations /migrations
WORKDIR /
EXPOSE 8080 3000 9000
ENTRYPOINT ["/pvz-service"]
