# Imagen del front de OddysMedic, en dos etapas.
#
# Etapa 1 (compilar): Node construye los archivos estáticos con Vite.
# Etapa 2 (servir): nginx sirve esos archivos. La imagen final no lleva Node ni node_modules.

FROM node:22-alpine AS compilar
WORKDIR /app

# corepack activa la versión exacta de pnpm que fija package.json ("packageManager").
RUN corepack enable

# Primero solo los archivos de dependencias, para aprovechar la caché de capas de Docker.
COPY package.json pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile

COPY . .

# Vite «hornea» las variables VITE_* dentro del JavaScript al compilar: por eso la dirección
# de la API llega como argumento de construcción y no como variable del contenedor.
# Vacía = modo demostración (sin backend).
ARG VITE_API_URL=""
ENV VITE_API_URL=${VITE_API_URL}
RUN pnpm build

FROM nginx:1.29-alpine
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=compilar /app/dist /usr/share/nginx/html
EXPOSE 80
