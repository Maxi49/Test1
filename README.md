# AirNotes

Red social de notas geolocalizadas: los usuarios dejan notas en ubicaciones reales del mundo con título, descripción, fotos (tomadas en la app o desde galería) y audio, controlando quién puede ver el pin en el mapa y cuándo se desbloquea el contenido por proximidad física.

---

## Estado Actual del Proyecto

| Módulo | Estado | Detalles |
|---|---|---|
| **Backend (`backend/`)** | **Completado, testeado y refactorizado** | Go 1.26 + Fiber v3 + GORM v2 + PostgreSQL 16 + `ffmpeg`. Construido con **TDD ciego real** (Agente A tests → Agente B implementación a ciegas bloqueado por `.agents/hooks.json` → pase de refactorización). `go vet ./...` y `go test -race -count=1 -p 1 ./...` en verde en los 6 paquetes de test contra `airnotes_test`. |
| **Guard TDD y Estándares (`.agents/`, `AGENTS.md`)** | **Configurado y activo** | Hook `PreToolUse` en `.agents/hooks.json` (`off` \| `test_author` \| `blind_impl`) + protección permanente de `.env`. Reglas de ingeniería y sincronización obligatoria de documentación en `AGENTS.md`. |
| **Frontend (`frontend/`)** | **Completado y verificado** | Prototipo web mobile-first en **React 19 + TypeScript + Vite 7 + Tailwind CSS v4 + ShadCN + RareUI (`swamimalode07/rare-ui` + `motion`) + MapLibre GL JS (OpenFreeMap)**. Incluye `ErrorBoundary` y tracer de desarrollo (`/__debug/trace` → `frontend/debug-trace.jsonl`). `npm test` (32 tests Vitest en 7 suites), `npx tsc --noEmit`, `npm run build` (HTTP y `VITE_HTTPS=true`) y smoke E2E en vivo vía proxy `/api` → Go + PostgreSQL + `ffmpeg` en verde. |

---

## Estructura del Repositorio

```text
AirNotes/
├── AGENTS.md                   # Estándares de ingeniería (doc-first, reutilización pragmática, refactor y docs vivas)
├── README.md                   # Este archivo (estado actual, setup local y próximos pasos)
├── .agents/
│   ├── hooks.json              # Hook PreToolUse de Antigravity para guard TDD y protección de .env
│   ├── tdd-guard.py            # Script que impone modos off / test_author / blind_impl
│   └── tdd-mode                # Modo actual del guard (actualmente: off)
└── backend/
    ├── SPEC.md                 # Fuente de verdad completa del backend (contratos, DTOs, rutas, reglas y edge cases)
    ├── .env.example            # Variables de entorno por defecto
    ├── go.mod / go.sum         # Dependencias Go 1.26
    ├── cmd/api/main.go         # Punto de entrada HTTP + migraciones + graceful shutdown
    ├── migrations/001_init.sql # Esquema PostgreSQL 16 + índices y constraints (embebido en el binario)
    └── internal/
        ├── config/             # Carga de variables de entorno con defaults seguros
        ├── db/                 # Conexión GORM v2, RunMigrations y TruncateAll
        ├── domain/             # Modelos, Haversine/geo, políticas de acceso/sneaky/desbloqueo, política de foto principal
        ├── handler/            # Handlers HTTP Fiber v3 (JSON + multipart + streaming autorizado)
        ├── middleware/         # JWT oficial (gofiber/contrib/v3/jwt HS256) y mapeo centralizado de errores
        ├── repository/         # Repositorios PostgreSQL con GORM v2 (User, Friendship, Note)
        ├── server/             # Wiring de Fiber v3, rutas y tests HTTP E2E
        ├── service/            # Casos de uso (Auth, User, Friendship, Note, Media) y DTOs
        ├── storage/            # MediaStorage en disco local + normalizador de audio con ffmpeg
        └── validation/         # Adaptador de go-playground/validator/v10 para Fiber v3
└── frontend/
    ├── components.json         # Configuración ShadCN + registro @rare-ui (swamimalode07/rare-ui)
    ├── vite.config.ts          # Proxy /api -> 127.0.0.1:8080, middleware dev /__debug/trace, host/allowedHosts, HTTPS opcional
    ├── vitest.config.ts        # Suite de tests Vitest + jsdom + Testing Library
    └── src/
        ├── api/                # Cliente HTTP tipado alineado 1-a-1 con backend/SPEC.md (con telemetría dev sin credenciales)
        ├── components/
        │   ├── ErrorBoundary.tsx # ErrorBoundary React con recuperación visual y reporte inmediato al tracer
        │   ├── ui/             # Componentes ShadCN adaptados al tema editorial cálido
        │   ├── rareui/         # Componentes RareUI (AnimatedCounter, DeleteButton, VoiceNote, FloatingDock)
        │   ├── map/            # AirNotesMap (MapLibre GL + OpenFreeMap + anillo 150m + telemetría completa) y GpsControlPopover
        │   ├── media/          # AuthorizedImage, AuthorizedAudioPlayer, InAppCameraCapture, AudioRecorder
        │   └── notes/          # NoteDetailSheet (arco circular de fotos), LockedNoteSheet, NoteEditorSheet
        ├── context/            # AuthContext (JWT + /api/users/me) y LocationContext (GPS real + Simulador)
        ├── hooks/              # useAuthorizedMediaUrl (fetch Bearer + Object URL + revoke limpio)
        ├── lib/                # Utilidades geo/Haversine, etiquetas de visibilidad, tracer.ts (telemetría dev), cn()
        └── views/              # AuthView, MapView, ProfileView (propio y terceros), FriendsView
```

---

## Reglas Clave Implementadas en el Backend

Ver el detalle exacto de cada endpoint, payload y código HTTP en [`backend/SPEC.md`](backend/SPEC.md).

- **Contenido mínimo**: `title` y `description` obligatorios (no vacíos); imágenes y audio opcionales.
- **Coordenadas inmutables**: `latitude` y `longitude` se fijan al crear la nota y no se pueden modificar al editar (`PUT /api/notes/:id` devuelve `400 IMMUTABLE_COORDINATES` si se envían). Edición y borrado permitidos al dueño desde cualquier ubicación.
- **4 niveles de visibilidad**: `PUBLIC_GLOBAL`, `PUBLIC_ONSITE`, `FRIENDS_ONLY`, `PRIVATE_TOTAL`. El backend nunca envía pines ni datos que el usuario no tiene permiso de ver.
- **Pines bloqueados por distancia**: si un pin es visible pero aún no está desbloqueado, el JSON omite completamente `title`, `description`, `images`, `audio` y `updated_at`.
- **`Sneaky` + descubrimiento persistente**: oculto a terceros hasta entrar en el radio de proximidad (default `150m`); una vez descubierto persiste en `note_discoveries`. Siempre oculto en perfiles ajenos; el dueño siempre ve todas sus notas.
- **Desbloqueo persistente de contenido + revocación inmediata**: al abrir una nota en sitio dentro del radio, `content_unlocked_at` persiste para reabrirla luego desde cualquier lugar. Si el dueño la borra, la pasa a `PRIVATE_TOTAL` o termina la amistad en una `FRIENDS_ONLY`, el acceso se revoca de inmediato.
- **Imágenes y foto principal**: orígenes `in_app` y `gallery` (carga múltiple). Por defecto `in_app` es principal; si no existe, la primera `gallery`. Cambiable en cualquier momento sin violar el índice único parcial `uq_note_images_one_primary`.
- **Audio y media segura**: normalización con `ffmpeg` a `.m4a` (`audio/mp4`) para compatibilidad Android/iOS; archivos servidos exclusivamente por endpoints autenticados y autorizados (`/api/notes/:id/images/:imageId` y `/api/notes/:id/audio`).

---

## Requisitos Locales y Cómo Correr el Backend

### Requisitos instalados en esta máquina
- **Go 1.26+**
- **PostgreSQL 16** corriendo en `127.0.0.1:5432` con las bases locales ya creadas:
  - `airnotes_dev`
  - `airnotes_test`
- **ffmpeg** disponible en `PATH` (usado para normalizar audio a `.m4a`)

### Variables de entorno (defaults en `backend/internal/config/config.go` y `backend/.env.example`)
| Variable | Default |
|---|---|
| `PORT` | `8080` |
| `DATABASE_URL` | `postgres://maxigimenez@127.0.0.1:5432/airnotes_dev?sslmode=disable` |
| `TEST_DATABASE_URL` | `postgres://maxigimenez@127.0.0.1:5432/airnotes_test?sslmode=disable` |
| `JWT_SECRET` | `airnotes-dev-secret-change-in-production` |
| `JWT_EXPIRY_HOURS` | `168` |
| `PROXIMITY_RADIUS_METERS` | `150` |
| `MEDIA_STORAGE_DIR` | `./data/media` |
| `FFMPEG_PATH` | `ffmpeg` |
| `CORS_ALLOW_ORIGINS` | `*` |

### Comandos útiles
```bash
# Levantar el backend local (aplica migraciones automáticamente en airnotes_dev)
cd backend
go run ./cmd/api

# Verificación estática y suite completa con detector de race conditions
# (usar -p 1 porque los tests de repository y server comparten airnotes_test)
cd backend
go vet ./...
go test -race -count=1 -p 1 ./...
```

---

## Flujo TDD Ciego (`.agents/hooks.json`)

Para mantener la separación estricta entre autoría de tests e implementación en futuras iteraciones del backend:
1. Actualizar `backend/SPEC.md` y los contratos/stubs.
2. Poner `.agents/tdd-mode` en `test_author` → el agente de tests solo puede crear/editar `*_test.go` (TDD Red).
3. Poner `.agents/tdd-mode` en `blind_impl` → el runtime bloquea a cualquier subagente de leer, buscar, editar o ejecutar `*_test.go` o `go test` mientras implementa guiándose solo por `SPEC.md` (TDD Green + Refactor).
4. El coordinador ejecuta `go test -race -count=1 -p 1 ./...` y devuelve a `off` al terminar.

---

## Cómo Correr el Frontend y Probar en Celular Real

### Desarrollo local (desktop)
```bash
# Terminal 1: Backend en puerto 8080
cd backend
go run ./cmd/api

# Terminal 2: Frontend en puerto 5173 (con proxy /api -> http://127.0.0.1:8080)
cd frontend
npm install
npm run dev
```

### Testing en celular real (GPS, cámara en vivo y micrófono requieren HTTPS)
- **Opción A — Túnel HTTPS rápido (recomendado, certificado válido sin advertencias)**:
  ```bash
  # Terminal 1: backend (8080)
  cd backend && go run ./cmd/api
  # Terminal 2: frontend HTTP (5173)
  cd frontend && npm run dev
  # Terminal 3: túnel HTTPS público temporal apuntando a Vite
  cloudflared tunnel --url http://localhost:5173
  ```
- **Opción B — HTTPS local en red Wi-Fi (`@vitejs/plugin-basic-ssl`)**:
  ```bash
  cd frontend
  npm run dev:https
  # Abrir https://<IP-LOCAL-DE-TU-MAC>:5173 en el celular y aceptar el certificado local
  ```

### Dev Tracer (Diagnóstico en vivo desde celular)
En modo desarrollo (`npm run dev` / `npm run dev:https` / `cloudflared`), el frontend envía automáticamente telemetría por batches al middleware dev de Vite (`POST /__debug/trace`) — sin incluir nunca contraseñas ni tokens JWT:
- **Log persistido**: `frontend/debug-trace.jsonl` (ignorado en `frontend/.gitignore`), además de un resumen legible en la terminal de Vite (`[TRACE HH:MM:SS.mmm] ...`).
- **Qué captura**: sesión y viewport, estado de pantalla y DOM (`#root` / `<canvas>`), errores globales (`window.error`, `unhandledrejection`, `ErrorBoundary`), clicks/taps/pinch/wheel, ciclo de vida completo de MapLibre GL (`zoom`, `move`, `drag`, `idle`, `resize`, `error`, `webglcontextlost`/`restored`, detección de canvas `0x0` o `NaN`), actualizaciones de GPS, llamadas API (`/api/*`) y transiciones de tabs/sheets.
- **Limpiar el trace**:
  ```bash
  curl -X DELETE http://localhost:5173/__debug/trace
  ```
- **Activar/desactivar desde el navegador**: `localStorage.setItem("airnotes_trace", "0")` (desactivar) o `"1"` (forzar).

### Verificación del frontend
```bash
cd frontend
npm test
npx tsc --noEmit
npm run build
```

---

## Próximos Pasos

- **Verificación interactiva en navegador y celular real**: probar captura `getUserMedia`, grabación `MediaRecorder` → normalización `ffmpeg` `.m4a`, descubrimiento `sneaky` y desbloqueo por proximidad usando tanto GPS real como el **Simulador GPS** integrado en el mapa.
- **Evolución futura (v2)**: app móvil nativa en React Native bare (sin Expo) reutilizando este mismo backend.
