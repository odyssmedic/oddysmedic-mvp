# Publicar la demo en internet

Al final tendrás la misma demo que en tu PC (con Bruno y «Alumno nuevo»):

| Pieza | Dónde | Plan |
| --- | --- | --- |
| Front (lo que se ve) | Vercel | Hobby (gratis) |
| API (Go) | Render, Docker, región Virginia | Free |
| Base de datos (PostgreSQL 16) | Render, región Virginia | Free |

Sigue los pasos en orden. Necesitas: tu cuenta de GitHub con acceso a la organización **odyssmedic**, una cuenta
en [Render](https://render.com) y otra en [Vercel](https://vercel.com), y en tu PC: Git Bash y Go 1.27.

> **Antes de empezar, dos cosas que conviene saber**
> - La base gratis de Render **vence a los 30 días** (hay 14 de gracia) y luego se borra. Ver el paso 8.
> - **Vercel gratis no puede conectar un repositorio privado de una organización.** Por eso el paso 5 sube el
>   front desde tu PC (opción A). Las otras opciones están allí.

## 0. El repo en GitHub

El repositorio es [`odyssmedic/oddysmedic-mvp`](https://github.com/odyssmedic/oddysmedic-mvp). Cada push a `main` corre los checks
(`.github/workflows/ci.yml`): pestaña **Actions** del repo. Render solo publica un commit si pasan.

## 1. Dar acceso a Render a la organización

1. Entra a [dashboard.render.com](https://dashboard.render.com) con tu GitHub.
2. **New → Blueprint** → **Connect GitHub** (o «Configure account»).
3. GitHub te pregunta dónde instalar la app de Render: elige **odyssmedic** y dale acceso al repo
   `oddysmedic-mvp` (basta con ese). Si no eres dueño de la organización, un dueño tiene que aprobarlo.
   Se revisa o se quita en GitHub → odyssmedic → **Settings → GitHub Apps**.

Para Vercel solo hace falta si eliges conectar el repo (opciones B o C del paso 5): se instala igual desde
[github.com/apps/vercel](https://github.com/apps/vercel).

## 2. Crear la API y la base en Render

1. **New → Blueprint** → elige `odyssmedic/oddysmedic-mvp`. Render lee `render.yaml`.
2. Te pide dos valores:
   - `CORS_ORIGENES`: por ahora escribe `http://localhost:5173` (lo cambias en el paso 6).
   - `CORS_PATRON_PREVIEW`: déjalo vacío.
3. **Apply**. Crea la base `oddysmedic-db` y el servicio `oddysmedic-api`. La primera vez tarda unos minutos.
   La API crea las tablas sola al arrancar.

## 3. Copiar las dos direcciones

- **URL de la API:** abre el servicio `oddysmedic-api`; arriba está, algo como
  `https://oddysmedic-api.onrender.com` (puede traer un sufijo). Compruébala abriendo `…/api/salud`: debe
  responder `{"estado":"ok","entorno":"demo"}`.
- **External Database URL:** abre la base `oddysmedic-db` → **Connections** → *External Database URL*. Es una
  contraseña: no la pegues en el repo, en un chat ni en una captura.

## 4. Cargar la demo en la base de Render

En **Git Bash**, en la carpeta del repo, con la URL externa **entre comillas**:

```bash
DATABASE_URL="postgresql://USUARIO:CLAVE@dpg-XXXX-a.virginia-postgres.render.com/oddysmedic" ./scripts/preparar_demo.sh
```

- Te pide escribir `REINICIAR` (borra el progreso de esa base).
- Carga los dos Excel y siembra a Bruno. Por internet **tarda varios minutos**.
- El cifrado (`sslmode=require`) lo agrega el script solo.
- Para volver a dejar la demo limpia otro día, es el mismo comando. Solo para borrar el progreso:
  `DATABASE_URL="…" ./scripts/reiniciar_progreso.sh`.

## 5. Publicar el front en Vercel

### Opción A (recomendada: gratis y el repo sigue privado) — subirlo desde tu PC

```bash
cd src/front
npx vercel@latest login
npx vercel@latest link                        # crea el proyecto, p. ej. «oddysmedic»
npx vercel@latest env add VITE_API_URL production              # pega la URL de la API (sin / al final)
npx vercel@latest env add ENABLE_EXPERIMENTAL_COREPACK production   # escribe 1
npx vercel@latest --prod
```

- Se ejecuta **dentro de `src/front`**, así que no hay que configurar «Root Directory».
- Al terminar muestra la URL pública. Para publicar cambios del front: `npx vercel@latest --prod` otra vez.
- No se publica solo con cada push. Si eso importa, usa la opción B o C.

### Opción B — conectar el repo (requiere plan Pro, unos 20 USD por usuario al mes)

Vercel → **Add New → Project** → importa `odyssmedic/oddysmedic-mvp` → **Root Directory: `src/front`** →
variables de entorno `VITE_API_URL` (URL de la API) y `ENABLE_EXPERIMENTAL_COREPACK=1` → **Deploy**.

### Opción C — hacer público el repo

Como la B pero en plan gratis. Ojo: quedarían visibles el banco de casos y los documentos de `docs/`.

> Si no defines `VITE_API_URL`, el sitio **funciona pero con datos de demostración, sin servidor**. La variable se
> incrusta al compilar: si la cambias, hay que volver a publicar.

## 6. Autorizar el front en la API

En Render → `oddysmedic-api` → **Environment** → `CORS_ORIGENES`: pon la URL final de Vercel, sin `/` al final
(por ejemplo `https://oddysmedic.vercel.app`). Varias se separan con comas. **Save changes** (se reinicia sola).

Si quieres que también funcionen las *preview* de Vercel, `CORS_PATRON_PREVIEW` admite un `*` en la primera
parte, p. ej. `https://oddysmedic-*-tu-equipo.vercel.app` (nunca `https://*.vercel.app`: se rechaza).

## 7. Checklist

- [ ] `https://TU-API.onrender.com/api/salud` responde `ok`.
- [ ] La URL de Vercel abre la portada y «Empezar mi primera misión» lleva a elegir perfil.
- [ ] «Entrar como Bruno»: aparece su inicio con misiones recientes y «Manejo terapéutico».
- [ ] «Empezar como alumno nuevo»: sale la bienvenida y luego «Conociendo tu nivel · misión 1 de 5».
- [ ] Juega una misión completa hasta el resultado.
- [ ] Recarga (F5) estando en una misión (`/sesion/…`): no debe dar 404.
- [ ] Deja la página 20 minutos y vuelve a navegar: sale «Despertando el servidor…» y carga sola.

Si algo falla:
- «No pudimos conectar con el servidor» y en la consola del navegador aparece *CORS*: revisa el paso 6.
- Sale la demo de Elena aunque definiste la API: falta `VITE_API_URL` al compilar (paso 5).
- La API no arranca: Render → `oddysmedic-api` → **Logs**.

## 8. Límites del plan gratis y respaldo

- La API **se duerme tras 15 minutos** sin visitas y tarda cerca de un minuto en volver (el front lo avisa).
- La base gratis **vence a los 30 días** de creada; hay 14 días de gracia para pasarla a un plan de pago y
  después **Render la borra con sus datos**. Solo se permite una base gratis por espacio de trabajo, 1 GB, sin
  respaldos automáticos.
- La pantalla `/admin/carga` y la API de administración **no tienen contraseña** (decisión actual): cualquiera
  con el enlace puede subir un banco. Si la base queda rara, vuelve a correr el paso 4.

**Respaldar antes de que venza** (con Docker abierto; guarda un archivo fuera del repo):

```bash
MSYS_NO_PATHCONV=1 docker run --rm postgres:16-alpine \
  pg_dump --no-owner "postgresql://USUARIO:CLAVE@dpg-XXXX-a.virginia-postgres.render.com/oddysmedic?sslmode=require" \
  > ~/respaldo-oddysmedic.sql
```

Para restaurarlo en una base nueva y **vacía** (antes de que la API arranque contra ella):

```bash
MSYS_NO_PATHCONV=1 docker run --rm -i postgres:16-alpine \
  psql "postgresql://…nueva…?sslmode=require" < ~/respaldo-oddysmedic.sql
```

Si solo te importa la demo (no el progreso de quienes probaron), no hace falta respaldo: crea la base de nuevo y
corre el paso 4.
