# 5g-status-api

![CI](https://github.com/adarshmanoj29-coder/5g-status-api/actions/workflows/ci.yml/badge.svg)

A small REST API in Go for the subscriber database of an Open5GS 5G core. It replaces the `open5gs-dbctl` shell script with a validated HTTP interface, and it runs next to my [private 5G lab](https://github.com/adarshmanoj29-coder/private-5g-lab).

## Endpoints

| Method | Path | What it does |
|---|---|---|
| GET | `/health` | API status and whether MongoDB is reachable |
| GET | `/subscribers` | List all provisioned SIMs (IMSI, slices, DNNs, AMBR) |
| GET | `/subscribers/{imsi}` | One subscriber |
| POST | `/subscribers` | Provision a new SIM |

SIM security keys (K, OPc) can be written but are **never returned**: the MongoDB queries exclude the `security` field, and a test checks that no key leaks into a response.

## Example

```bash
curl -s localhost:8081/health
curl -s localhost:8081/subscribers

curl -s -X POST localhost:8081/subscribers \
  -H 'Content-Type: application/json' \
  -d '{"imsi":"999700000000002","k":"465B5CE8B199B49FAA5F0A2EE238A6BC","opc":"E8ED289DEBA952E4283B54E88E6183CA"}'
```

Input is validated (IMSI 15 digits, K and OPc 32 hex characters, unknown JSON fields rejected). Duplicate IMSIs return `409 Conflict`.

## Proof: SIM provisioned by the API attaches to the 5G network

Adding IMSI 999700000000002 through `POST /subscribers`, then registering a UERANSIM UE with that SIM. Registration, authentication and the PDU session succeed, and the UE gets IP 10.45.0.5.

![UE attach](docs/ue2-attach.webp)

## Run

```bash
# locally
go run .

# in Docker, next to the MongoDB container
docker build -t 5g-status-api .
docker run --rm --network host 5g-status-api
```

Configuration through environment variables: `MONGO_URI` (default `mongodb://localhost:27017`), `MONGO_DB` (default `open5gs`), `PORT` (default `8081`).

## Design

- `Store` interface with two implementations: MongoDB in production, an in-memory fake in tests, so the handler tests need no database
- Go standard library router (method and path patterns), no web framework
- Request logging, request body size limit, timeouts, graceful shutdown on SIGTERM
- Multi-stage Docker build into a distroless, non-root image

## CI/CD

GitHub Actions on every push: `gofmt` check, `go vet`, `go test -race`, then build the Docker image and push it to GitHub Container Registry (`ghcr.io/adarshmanoj29-coder/5g-status-api`).

## Next

- Prometheus `/metrics` endpoint
- Helm chart for k3s
