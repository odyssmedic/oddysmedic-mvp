FROM golang:1.27.1-alpine AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG SERVICE
RUN CGO_ENABLED=0 go build -trimpath -o /service ./cmd/${SERVICE}
FROM alpine:3.22
RUN apk add --no-cache ca-certificates wget && adduser -D -u 10001 odyss
COPY --from=build /service /service
USER odyss
ENTRYPOINT ["/service"]
