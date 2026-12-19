# Imagen de la API de OddysMedic, en dos etapas.
#
# Etapa 1 (compilar): una imagen con el compilador de Go produce dos ejecutables: la API y
#   el importador de línea de comandos.
# Etapa 2 (ejecutar): una imagen mínima que solo lleva esos ejecutables.
# Así la imagen final pesa pocos megas y no contiene ni el código fuente ni el compilador.

FROM golang:1.27-alpine AS compilar
WORKDIR /app

# Primero solo los archivos de dependencias: Docker guarda esta capa en caché y no vuelve a
# descargar los módulos mientras go.mod y go.sum no cambien.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
# -ldflags="-s -w" quita símbolos de depuración: la imagen pesa bastante menos.
# CGO_ENABLED=0 produce binarios estáticos, que corren en Alpine sin librerías adicionales.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /salida/ ./cmd/api ./cmd/importer

FROM alpine:3.22
# ca-certificates: para conexiones TLS a una base remota. wget: lo usa el healthcheck.
RUN apk add --no-cache ca-certificates wget && adduser -D -u 10001 oddys
COPY --from=compilar /salida/api /salida/importer /usr/local/bin/
# El proceso no corre como root.
USER oddys
EXPOSE 8080
ENTRYPOINT ["api"]
