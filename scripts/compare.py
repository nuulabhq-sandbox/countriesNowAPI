"""Compare a local Node image with the Laravel Go image. See docs/contributing.md."""

import http.client
import json
import statistics
import subprocess
import sys
import time
import urllib.parse as url
from concurrent.futures import ThreadPoolExecutor
from contextlib import ExitStack
from pathlib import Path

BASE = "/api/v0.1/countries"
DOC = json.loads((Path(__file__).resolve().parents[1] / "public/openapi.json").read_text())
PORTAL = ["/iso", "/codes", "/states", "/states/q?iso2=US", "/states/q?country=Bahamas"] * 10
FIXES = {
    "/cities/q?country=Antarctica": [],
    "/cities/q?country=South%20Sudan": ["Yirol"],
    "/population/filter/q": [],
    "/population/filter/q?country=Missing&iso2=XX": [],
}


def cases():
    samples = {
        "/state/cities/q": {"country": "Nigeria", "state": "Lagos"},
        "/positions/range/q": {"type": "lat", "min": -20, "max": 25},
        "/population/filter/q": {"year": 2012, "limit": 3},
        "/population/cities/q": {"city": "Lagos"},
        "/population/cities/filter/q": {"limit": 3},
    }
    for path, methods in DOC["paths"].items():
        if "get" not in methods:
            continue
        yield path, None
        if path.endswith("/q"):
            payload = samples.get(path, {"country": "Nigeria"})
            yield path + "?" + url.urlencode(payload), None
            yield path[:-2], payload
            for query in ["country=Missing&iso2=XX", "iso2=us", "country=Bahamas", "country=Antarctica"]:
                if "population" not in path or "Missing" in query:
                    yield path + "?" + query, None

    for path in [
        "/states/q?iso2=BS",
        "/states/q?country=Trinidad%20and%20Tobago",
        "/states/q?country=Antigua%20%26%20Barbuda",
        "/states/q?country=united%20states",
        "/positions/range/q?type=long&min=-5&max=0",
        "/positions/range/q?type=unknown&min=0&max=1",
        "/positions/range/q?type=lat&min=notanumber&max=12",
        "/state/cities/q?country=United%20States&state=Texas",
        "/state/cities/q?country=Nigeria&state=Missing",
        "/info?returns=capital,currency,unicodeFlag,iso2,iso3,flag,dialCode,states,cities",
        "/info?returns=invalid",
        "/info?returns=states",
        "/cities/q?country=Turkey",
        "/cities/q?iso2=TR",
        "/cities/q?country=United%20States",
        "/cities/q?country=Fiji",
        "/cities/q?country=Andorra",
        "/cities/q?country=South%20Sudan",
        "/capital/q?iso2=VA",
        "/missing",
    ]:
        yield path, None
    for country in [
        "Trinidad & Tobago",
        "Côte d'Ivoire",
        "Åland Islands",
        "São Tomé and Príncipe",
        "Bahamas",
    ]:
        yield "/states", {"country": country}


def request(port, path, body=None):
    conn = http.client.HTTPConnection("127.0.0.1", port, timeout=10)
    try:
        if body is None:
            conn.request("GET", path)
        else:
            conn.request("POST", path, json.dumps(body), {"Content-Type": "application/json"})
        response = conn.getresponse()
        data = response.read()
        if body is not None:
            target = url.urlsplit(response.getheader("Location", ""))
            return response.status, (target.path, url.parse_qs(target.query, keep_blank_values=True))
        if response.getheader("Content-Type", "").startswith("application/json"):
            data = json.loads(data)
        return response.status, data
    finally:
        conn.close()


def docker(*args):
    return subprocess.check_output(["docker", *args], text=True).strip()


def start(image, stack):
    cid = docker("run", "--rm", "-d", "-p", "127.0.0.1::3000", image)
    stack.callback(docker, "stop", "-t", "1", cid)
    port = int(docker("port", cid, "3000").split(":")[-1])
    for _ in range(80):
        try:
            if request(port, "/")[0] == 200:
                return cid, port
        except ConnectionError:
            pass
        time.sleep(0.1)
    raise RuntimeError(f"{image} failed its health check")


def memory(containers):
    values = []
    for cid, _ in containers:
        raw = docker("stats", "--no-stream", "--format", "{{.MemUsage}}", cid)
        used = raw.split()[0]
        if not used.endswith("MiB"):
            raise RuntimeError(f"Expected MiB, received {raw}")
        values.append(float(used[:-3]))
    return values


def run(index):
    time.sleep(index * 5)
    with ExitStack() as stack:
        containers = [start(image, stack) for image in sys.argv[1:]]
        ports = [port for _, port in containers]
        for path in PORTAL:
            old, new = (request(p, BASE + path) for p in ports)
            if old != new or old[0] != 200 or not old[1]["data"]:
                raise ValueError(f"Portal mismatch on {path}")
        time.sleep(30)
        portal = memory(containers)
        checked = 0
        fixes = set()
        for path, body in cases():
            old, new = (request(p, BASE + path, body) for p in ports)
            if path in FIXES:
                valid = (
                    old[0] == 500 and new[0] == 200 and new[1]["data"] == FIXES[path] and not new[1]["error"]
                )
                fixes.add(path)
            elif path == "/random":
                valid = (
                    old[0] == new[0] == 200
                    and old[1]["msg"] == new[1]["msg"]
                    and old[1]["data"].keys() == new[1]["data"].keys()
                )
            else:
                valid = old == new and old[0] in ([301] if body is not None else [200, 400, 404])
            if not valid:
                raise ValueError(f"Mismatch on {path} ({old[0]}, {new[0]})")
            if body is not None:
                target, params = new[1]
                destination = target + "?" + url.urlencode(params, doseq=True)
                follow_old, follow_new = (request(p, destination) for p in ports)
                if follow_old != follow_new or follow_new[0] not in (200, 400, 404):
                    raise ValueError(f"Redirect target mismatch on {path}")
            checked += 1
        if fixes != FIXES.keys() or checked != 131:
            raise ValueError(f"Incomplete comparison ({checked} cases)")
        active = memory(containers)
        time.sleep(30)
        full = memory(containers)
        print(
            f"Pair {index + 1}: {len(PORTAL)} portal requests, {checked} comparisons, {len(fixes)} expected fixes, 0 unexpected differences. MiB {portal} {full} immediate {active}",
            flush=True,
        )
        return portal + full


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit("Usage: python3 scripts/compare.py NODE_IMAGE GO_IMAGE")
    for image in sys.argv[1:]:
        print(
            docker("image", "inspect", "--format", "{{.Id}} {{.Architecture}} {{.Config.User}}", image),
            flush=True,
        )
    with ThreadPoolExecutor(max_workers=5) as pool:
        results = list(pool.map(run, range(5)))
    for label, values in zip(["Node portal", "Go portal", "Node full", "Go full"], zip(*results)):
        print(f"{label}: median {statistics.median(values)} MiB, range {min(values)} to {max(values)} MiB")
