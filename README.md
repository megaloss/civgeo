# CivGeo — Co-op Geolocation Strategy Game

Co-op geolocation strategy game (inspired by classic 4X builders) built on **H3 Resolution 10** (~65m hexagons) and **OpenStreetMap**, starting in **Pijnacker – Delft (NL)**.

## Components

| Component | Stack | Documentation |
| :--- | :--- | :--- |
| **Android Client** (`android/`) | Kotlin, Jetpack Compose, MapLibre Native SDK | [android/README.md](android/README.md) |
| **Game API Server** (`server/`) | Go 1.23, `chi/v5`, `pgx/v5`, `h3-go/v4` | [server/README.md](server/README.md) |
| **World Importer** (`importer/`) | Python 3.12, `osmium`, `shapely`, `h3` | [importer/README.md](importer/README.md) |
| **Database** (`db`) | PostgreSQL 16 + PostGIS 3.4 | [001_init.sql](server/internal/db/migrations/001_init.sql) |

## Documentation Index

* [docs/GAME_DESIGN.md](docs/GAME_DESIGN.md) — Current v1 game mechanics, terrain yields, findings, co-op structures, and scoring.
* [docs/VISUAL_STYLE.md](docs/VISUAL_STYLE.md) — "Acrylic on Primed Canvas" visual style guide, color palette, silhouettes, and asset specs.
* [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) — System design, H3 grid choices, stateless delta sync, atomic claims, and event bus.
* [docs/API.md](docs/API.md) — Complete HTTP endpoint contracts, payloads, structure costs, and error codes.

## Quickstart

```bash
cp .env.example .env
docker compose up -d --build db api
docker compose --profile tools run --rm osm-importer --prune-region-findings
```
