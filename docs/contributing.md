# Contributing

Branch from the current `master` and run `make check` before opening a pull request. The checks run the race detector, vet and formatting checks. Use `make build` for a local binary.

## Updating data

The JSON files in `data/` are embedded in the executable. Rebuild after editing them. They preserve the order and spelling of the original v0.1 datasets. They have different coverage, and ISO codes can have aliases.

- `countries.json` supplies capitals, currencies, Unicode flags and the base list for `/info`.
- `flags.json` supplies flag images and the portal's ISO list.
- `codes.json` supplies dial codes, positions and random countries.
- `states.json` supplies the state dropdown and the state field in `/info`. Only `/info` includes state IDs.
- `cities.json` supplies the base city list and `/info?returns=cities`.
- `state-cities.json` supplies state-specific cities. Country searches combine both city sources in order and remove duplicates. The legacy Turkey lookup by name uses only the base list.

When adding a state, check both state files. Keep city names in their original order, including accents. The server reads the city datasets on first use and decodes the selected country's city lists as needed.

## Updating routes

Register routes with the Laravel Go router, keep the v0.1 envelope and update `public/openapi.json`. Include tests for successful, missing and unknown inputs. For a POST, check the redirect query as well as the final response. Exercise both JSON and URL-encoded form bodies.

For compatibility testing, build the base and candidate revisions as separate local Docker images. Compare status codes, decoded JSON and redirect destinations with the same inputs. Check the shape of the random response. Measure both containers with `docker stats --no-stream` after identical requests and idle periods.
