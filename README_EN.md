# PlusOne

[Chinese](README.md) | English

PlusOne is a Go web backend scaffold built with Gin and GORM. It provides configuration loading, database access, consistent API responses, logging, scheduled jobs, and graceful shutdown. This repository primarily demonstrates a clear Handler / Service / Model architecture. The built-in `demo` module is a replaceable development example rather than a complete product.

## Features

- Gin-based HTTP service with a clear layered architecture
- MySQL and GORM data access with independent, explicit database migrations
- Optional Redis client and connection pool
- Consistent JSON responses, application error codes, and HTTP status mapping
- Request IDs, access logging, CORS, and panic recovery middleware
- Structured logs rotated by calendar day and cleaned up according to a retention period
- Cron jobs using standard five-field expressions
- SIGINT / SIGTERM handling and graceful shutdown
- Health check plus sample record creation and lookup endpoints

## Technology Stack

| Component | Purpose |
| --- | --- |
| Go 1.25+ | Language and runtime |
| Gin | HTTP routing and request handling |
| GORM | ORM and database migrations |
| MySQL Driver | MySQL connectivity |
| go-redis/v9 | Optional Redis client |
| Viper | YAML configuration loading |
| robfig/cron/v3 | Background job scheduling |
| `log/slog` | Structured logging |

## Project Structure

```text
.
|-- cmd/server/              # Service entry point and command-line flags
|-- conf/                    # YAML configuration files
|-- internal/
|   |-- app/                 # Application assembly, lifecycle, database, and migrations
|   |   |-- app.go           # Dependency assembly, runtime lifecycle, and resource cleanup
|   |   |-- database.go      # MySQL and Redis initialization, connectivity checks, and cleanup
|   |   |-- migrate.go       # Standalone database migration execution
|   |   `-- modules.go       # Model, Service, Handler, and Router dependency assembly
|   |-- common/
|   |   |-- apperror/        # Application errors and error codes
|   |   |-- logger/          # Daily log rotation and retention cleanup
|   |   |-- response/        # Consistent HTTP responses
|   |   `-- util/            # Shared utilities
|   |-- config/              # Configuration types, loading, and validation
|   |-- cron/                # Job manager and sample jobs
|   |-- handler/             # HTTP input parsing and responses
|   |-- middleware/          # Request ID, logging, recovery, and CORS
|   |-- model/               # GORM models and data access
|   |-- router/              # Gin route registration
|   `-- service/             # Business logic
|-- web/                     # Placeholder for an independent frontend project
|-- bin/                     # Placeholder for build artifacts
|-- sbin/                    # Service start, stop, and restart scripts
`-- scripts/                 # Build and project rename scripts
```

`bin/` and `web/` are reserved for build artifacts and an independent frontend project. `sbin/` contains service lifecycle scripts, while `scripts/` contains build and project rename scripts.

## Quick Start

### 1. Prerequisites

- Go 1.25 or later
- An accessible MySQL instance
- Redis (optional and disabled by default)

Download the Go dependencies:

```bash
go mod download
```

### 2. Create the Database

The migration command creates or updates tables, but it does not create the database itself. First, create a database that matches the project configuration:

```sql
CREATE DATABASE IF NOT EXISTS plusone
  CHARACTER SET utf8mb4
  COLLATE utf8mb4_bin;
```

Then update the MySQL host, username, and password in [`conf/config.yaml`](conf/config.yaml). The password in the example configuration is intended for local development only. Replace it in production and protect the configuration file appropriately.

### 3. Run Migrations

```bash
go run ./cmd/server -migrate
```

The current migration creates or updates the `demos` table. Migrations are not run automatically when the service starts.

### 4. Start the Service

```bash
go run ./cmd/server
```

The service listens on `http://localhost:8323` by default. It checks MySQL connectivity during startup and also checks Redis when Redis is enabled.

When no configuration path is supplied, the application searches upward from the current working directory for `conf/config.yaml`. You can also provide the path explicitly:

```bash
go run ./cmd/server -c ./conf/config.yaml
# -config is equivalent to -c
```

### 5. Verify the Service

```bash
curl http://localhost:8323/api/health
```

Example response:

```json
{
  "code": 0,
  "message": "ok",
  "data": {
    "name": "plusone",
    "status": "ok",
    "started_at": "2026-07-22T23:00:00+08:00"
  },
  "request_id": "8b1efef0-4d84-4e76-a4ab-9d31a3f71d65"
}
```

## API

| Method | Path | Description |
| --- | --- | --- |
| `GET` | `/api/health` | Return the application name, status, and start time |
| `POST` | `/api/demo` | Create a sample record; `name` is required and limited to 64 characters |
| `GET` | `/api/demo/:id` | Retrieve a sample record by a positive integer ID |

Create a sample record:

```bash
curl -X POST http://localhost:8323/api/demo \
  -H "Content-Type: application/json" \
  -d '{"name":"first demo"}'
```

After a successful response, retrieve the record using its returned ID:

```bash
curl http://localhost:8323/api/demo/1
```

All endpoints use the following response envelope:

```json
{
  "code": 0,
  "message": "ok",
  "data": {},
  "request_id": "..."
}
```

Clients can supply a request trace identifier through the `X-Request-ID` header. If the header is omitted, the service generates an identifier automatically. The identifier is included in the response header, response body, and access log to simplify troubleshooting.

The built-in application error codes use five digits: `40000`, `40100`, `40300`, `40400`, `40500`, `40900`, `50000`, and `50300`. Each code maps to its corresponding HTTP status.

## Configuration

The configuration entry point is [`conf/config.yaml`](conf/config.yaml).

Configuration is currently loaded directly from YAML files and cannot yet be overridden with environment variables. Use separate files for different environments and select one with `-c` or `-config`.

| Section | Description |
| --- | --- |
| `app` | Application name, Gin mode, and listening port |
| `server` | HTTP read, write, and idle timeouts |
| `log` | Log directory, level, console output, source location, and retention period |
| `mysql` | MySQL address, credentials, driver parameters, and connection pool |
| `redis` | Redis switch, address, authentication, logical database, and connection pool |
| `cors` | Allowed browser origins and credential policy |
| `cron` | Enabled state and five-field expression for each scheduled job |

Relative log directories are resolved from the project directory. By default, logs are written to `logs/plusone-YYYY-MM-DD.log`. Set `log.retention_days` to `0` to disable automatic cleanup.

Redis is disabled by default with `redis.enabled: false`. Provide valid connection settings before enabling it. Add the frontend development server origin to `cors.allowed_origins`; paths and wildcard origins are not supported.

## Build and Checks

```bash
# Compile all packages; this repository currently has no test cases
go test ./...

# Run static analysis
go vet ./...

# Build a Linux/macOS executable
go build -o bin/plusone ./cmd/server

# Windows
go build -o bin/plusone.exe ./cmd/server
```

The compiled application supports the same flags as `go run`:

```text
-c, -config <path>  Specify the configuration file
-migrate            Run database migrations and exit
```

## Extending the Project

New business modules can follow the dependency direction used by the sample module:

```text
router -> handler -> service -> model -> MySQL
```

1. Define the model and data access in `internal/model`, then add the model to `AutoMigrate`.
2. Implement business rules in `internal/service`.
3. Parse HTTP input and produce responses in `internal/handler`.
4. Register routes in `internal/router` and assemble dependencies in `internal/app/modules.go`.

To add a scheduled job, register it in `internal/cron` and add a matching entry to the `cron` section of the configuration file.

## Frontend and Deployment

The Go service exposes JSON APIs only. It does not serve HTML or static assets, and the root path `/` returns a JSON 404 response. The `web/` directory is only a placeholder for an independent frontend project; the frontend must be developed, built, and deployed separately.

In production, deploy the frontend through a CDN or static hosting service, and use Nginx or an API gateway to reverse proxy `/api` to this service. Also consider the following deployment requirements:

- Set `app.mode` to `release`, keep `mysql.log_sql: false`, and restrict access to the configuration file.
- The service listens on `app.port` on all network interfaces by default. Use firewall or gateway rules to control access.
- The log directory is created automatically, so the runtime user must have permission to write to its parent directory.
- After receiving SIGINT or SIGTERM, the service waits up to 15 seconds for HTTP requests and scheduled jobs to stop.

The sample endpoints do not include authentication or list, update, and delete operations. The repository also does not include Docker, CI, systemd, Nginx, or packaging configuration. Add these components as required before using the project for a production workload.
