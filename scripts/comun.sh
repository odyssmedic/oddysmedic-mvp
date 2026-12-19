# Funciones que comparten preparar_demo.sh y reiniciar_progreso.sh. No se ejecuta solo: se carga con «source».

# host_de URL → el nombre del servidor de una URL postgres://usuario:clave@servidor:puerto/base?...
host_de() {
  local resto="${1#*://}"
  resto="${resto##*@}"
  resto="${resto%%[/?]*}"
  echo "${resto%%:*}"
}

# puerto_de URL → el puerto de la URL, o 5432 si no lo trae (así vienen las URL de Render).
puerto_de() {
  local resto="${1#*://}"
  resto="${resto##*@}"
  resto="${resto%%[/?]*}"
  if [[ "$resto" == *:* ]]; then echo "${resto##*:}"; else echo 5432; fi
}

# es_local SERVIDOR → éxito si la base está en este equipo.
es_local() {
  [[ "$1" == "localhost" || "$1" == "127.0.0.1" ]]
}

# normalizar_url URL → la misma URL; si la base está en otro equipo (Render) y no dice nada sobre TLS,
# agrega sslmode=require: esas bases solo aceptan conexiones cifradas.
normalizar_url() {
  local url="$1"
  if ! es_local "$(host_de "$url")" && [[ "$url" != *sslmode=* ]]; then
    if [[ "$url" == *\?* ]]; then url="${url}&sslmode=require"; else url="${url}?sslmode=require"; fi
  fi
  echo "$url"
}
