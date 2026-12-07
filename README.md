# SecureMeet

SecureMeet is a local React/WebRTC meeting app backed by a Go HTTP server. The Go backend handles meeting sessions, room state, WebRTC signaling, Google sign-in, browser telemetry reports, and audit exports. The optional native C++ detector is kept separate.

## Project structure

```text
backend/
  cmd/
    server/
      main.go                   # Go executable entry point
  internal/
    app/                        # Application lifecycle and feature handlers
      app.go                    # State, startup, Redis lifecycle, shutdown
      auth.go                   # Google OAuth and signed session tokens
      sessions.go               # Meeting session endpoints
      rooms.go                  # Room behavior, signaling, and SSE
      telemetry.go              # Detector, browser reports, and audit exports
      coordination.go           # Maps Redis data to in-memory app state
      routes.go                 # Wires application handlers into the HTTP API
      app_test.go               # Application and endpoint tests
    config/
      config.go                 # Environment and local .env configuration
    domain/
      user.go                   # User and session request types
    httpapi/
      server.go                 # Composes API, frontend, and middleware
      routes.go                 # API paths and HTTP-method mapping
    middleware/
      cors.go                   # CORS policy
    service/
      passcode.go               # Passcode hashing
      token.go                  # Signed token creation and verification
      google_oauth.go           # Google OAuth token exchange/profile lookup
    storage/
      redis.go                  # Redis connection, locks, persistence, and pub/sub
    utils/
      http.go                   # Bounded JSON request/response helpers
      values.go                 # Shared values and ID generation
    validation/
      meeting.go                # Meeting code and passcode validation
go.mod                          # Go module and dependencies
frontend/                 # React browser client
native/                   # Optional C++ host detector
```

The directories contain real Go packages with package boundaries that match
their responsibilities. `internal/app` owns application state and coordinates
its feature handlers; HTTP composition and route registration, CORS, configuration,
domain request types, storage connection setup, passcode service, validation,
and shared HTTP/value helpers are separate packages. The `internal` boundary
keeps implementation packages private to this module.

## Run locally

Requirements: Go 1.23+, Node.js/npm for the React development server, and optionally Docker for Redis.

1. Copy `.env.example` to `.env`. The Go server reads this local file; Google credentials are optional.
2. Start the Go API from the project root:

   ```powershell
   go run ./backend/cmd/server
   ```

3. In another terminal, install frontend dependencies and start Vite:

   ```powershell
   npm ci --prefix frontend
   npm run dev --prefix frontend
   ```

Open `http://localhost:5173`; Vite proxies `/api` to the Go server at `http://localhost:3000`.

Build the frontend and serve it from Go when needed:

```powershell
npm run build --prefix frontend
go run ./backend/cmd/server
```

The Go server serves `frontend/dist` when it exists.

## Optional Redis

The backend runs without Redis using in-memory meeting state. To keep state shared between local backend processes, start Redis with Docker Compose and set `REDIS_URL=redis://localhost:6379/0` in `.env`:

```powershell
docker compose up -d redis
```

Stop it with `docker compose down`.

## Integrity monitoring scope

- Browser checks (tab visibility and paste events) run in the frontend and are sent as client-reported telemetry. A server cannot inspect a remote participant's browser or device, and a participant can alter or disable client checks.
- The native C++ detector scans only the machine running the Go backend. It is optional and is not a remote-device scanner.
- Reports are signals, not proof of cheating. The backend does not terminate operating-system processes.

## Production & Docker

Build and run the full production stack (React static bundle + distroless Go API + Redis) via Docker Compose:

```powershell
docker compose up --build -d
```

- Liveness probe: `GET /api/health`
- Readiness probe (verifies Redis when configured): `GET /api/ready`
- When `APP_ENV=production`, `SESSION_SECRET` (minimum 32 characters) is strictly required and the server binds to `0.0.0.0` by default.

## Notes

- Google sign-in works only when its OAuth client settings are supplied. Guest meeting flows do not require Google credentials.
- WebRTC uses peer-to-peer signaling and does not include a media server or TURN service.
