FROM golang:1.25-alpine AS build
WORKDIR /app

COPY . .
WORKDIR /app/world-server
RUN go mod download
RUN CGO_ENABLED=0 GOOS=linux go build -o /app/world-server-bin .

FROM alpine:3.20
RUN apk --no-cache add ca-certificates tzdata
WORKDIR /app
COPY --from=build /app/world-server-bin ./world-server
COPY --from=build /app/assets ./assets

EXPOSE 8080
CMD ["./world-server"]
