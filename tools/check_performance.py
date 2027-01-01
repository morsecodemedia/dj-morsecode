"""Run local playback and large-history latency and allocation budgets."""

import re
import subprocess
import sys


BUDGETS = {
    "PlaybackSnapshot": (15_000_000, 128_000),
    "HistoryProjection100K": (500_000_000, 75_000_000),
    "LibrarySearch": (500_000_000, 8_000_000),
    "EnrichmentSession": (100_000_000, 4_000_000),
    "RadioLyricLookup": (5_000_000, 128_000),
}


def main():
    pattern = "^Benchmark(" + "|".join(BUDGETS) + ")$"
    result = subprocess.run(
        ["go", "test", "./cmd/dj", "-run", "^$", "-bench", pattern, "-benchmem", "-benchtime=10x"],
        check=True,
        capture_output=True,
        text=True,
    )
    print(result.stdout, end="")
    samples = {}
    for line in result.stdout.splitlines():
        match = re.match(r"^Benchmark(\w+?)(?:-\d+)?\s+\d+\s+([\d.]+) ns/op", line)
        allocated = re.search(r"\b(\d+) B/op\b", line)
        if match and allocated:
            samples[match[1]] = float(match[2]), int(allocated[1])
    failed = [
        name
        for name, limits in BUDGETS.items()
        if name not in samples or any(actual > limit for actual, limit in zip(samples[name], limits))
    ]
    if failed:
        print("Performance budgets missing or exceeded: " + ", ".join(failed), file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
