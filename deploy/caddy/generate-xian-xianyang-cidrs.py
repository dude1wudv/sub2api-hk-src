#!/usr/bin/env python3
"""Generate the Caddy named client-IP matcher from pinned ip2region sources."""

import argparse
import ipaddress
from pathlib import Path


ALLOWED_CITIES = ("西安市", "咸阳市")


def read_allowed_networks(path, version):
    previous_end = -1
    cities_found = set()
    networks = []
    with path.open(encoding="utf-8-sig") as source:
        for number, line in enumerate(source, 1):
            fields = line.strip().split("|")
            if len(fields) != 7:
                raise ValueError(f"{path}:{number}: expected 7 fields")
            try:
                start, end = (ipaddress.ip_address(value) for value in fields[:2])
            except ValueError:
                raise ValueError(f"{path}:{number}: invalid range address") from None
            if start.version != version or end.version != version:
                raise ValueError(f"{path}:{number}: expected IPv{version} range")
            if int(start) > int(end) or int(start) <= previous_end:
                raise ValueError(f"{path}:{number}: ranges must be ordered and disjoint")
            previous_end = int(end)
            if fields[2:4] == ["中国", "陕西省"] and fields[4] in ALLOWED_CITIES and fields[6] == "CN":
                cities_found.add(fields[4])
                networks.extend(ipaddress.summarize_address_range(start, end))

    for city in ALLOWED_CITIES:
        if city not in cities_found:
            raise ValueError(f"{path}: no IPv{version} ranges for {city}")
    return list(ipaddress.collapse_addresses(networks))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("ipv4_source", type=Path)
    parser.add_argument("ipv6_source", type=Path)
    args = parser.parse_args()
    try:
        ipv4 = read_allowed_networks(args.ipv4_source, 4)
        ipv6 = read_allowed_networks(args.ipv6_source, 6)
    except (OSError, ValueError) as exc:
        parser.error(str(exc))

    cidrs = " ".join(str(network) for network in ipv4 + ipv6)
    print(f"@xian_xianyang_client client_ip {cidrs}")


if __name__ == "__main__":
    main()
