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

## Repeat the migration check

Use Docker and Python 3.9 or newer. Allow about 3 GiB of free memory for the five pairs of containers. Run these commands from the repository root.

```sh
git archive 55f5def -- . ':(exclude).env' | docker build -t countries-node -
docker build -t countries-go .
python3 scripts/compare.py countries-node countries-go
```

The script starts each pair on loopback ports and alternates requests between the services. Each pair repeats five portal GET requests ten times, then checks 131 cases across the API. The script compares decoded JSON, follows redirects and checks the keys of the random record. It checks the two former server errors separately. It samples Docker memory after 30 idle seconds at each stage and stops each pair when the run ends.

The [measurements](memory.tsv) cover local Linux containers on ARM64. The [decision log](migration.tsv) records the changes and checks. A sample after requests is neither a peak measurement nor a limit on memory during requests.
