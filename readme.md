# CountriesNow API

A read-only country, state and city service built with [Laravel Go](https://laravel.com/go). The binary includes the v0.1 datasets, landing page and Swagger UI. It runs without Node.js, a database or an external data service.

## Run locally

Use Go 1.27.5 or a Go installation with automatic toolchain selection enabled.

```sh
go run .
curl 'http://localhost:3000/api/v0.1/countries/iso'
curl -L -H 'Content-Type: application/json' -d '{"country":"Bahamas"}' \
  http://localhost:3000/api/v0.1/countries/states
```

Open [Swagger UI](http://localhost:3000/swagger-docs/) for the full API or download the [OpenAPI document](http://localhost:3000/openapi.json). The homepage is at `/` and the health check is at `/up`.

## HTTP behavior

All lookups use the prefix `/api/v0.1/countries`. A POST with a JSON or URL-encoded form body issues a 301 to the corresponding GET query under `/q`. Clients must follow redirects. The ISO endpoint uses `Iso2` and `Iso3`, while states use `iso2` and `iso3`. The response envelope contains `error`, `msg` and, on success, `data`.

- The service allows 400 API requests per client per two-minute window. Counters are local to each process and reset on restart. On Railway the application trusts the immediate reverse proxy. Elsewhere it uses the direct peer.
- Successful GET responses carry ETags and a one-day client cache lifetime. The service does not retain a response per distinct query.
- This dataset has no population records. Population lists are empty and specific population lookups return 404. Filtering countries without a year now returns an empty list instead of failing on an empty dataset.
- A country found only in the state and city dataset now returns its available cities, or an empty list, instead of a server error.

## Build and verify

```sh
make check
make build
docker build -t countries .
docker run --rm -p 3000:3000 countries
```

The Dockerfile builds one static Linux executable and runs it as a non-root user. The server listens on `PORT` (default `3000`). Railway builds from `master`. Merging to that branch triggers deployment.

See [Contributing](docs/contributing.md) for dataset and compatibility checks. The API and datasets are derived from [CountriesNow](https://github.com/MartinsOnuoha/countriesNowAPI). See [LICENSE](LICENSE).
