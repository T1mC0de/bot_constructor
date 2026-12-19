"""Reject empty, failed or skipped-only test reports before publishing CI artifacts."""
import json
import sys
import xml.etree.ElementTree as ET
from pathlib import Path


def check_cabinet(lines):
    required = {"TestCabinetOwnershipAndPersistence", "TestManagerAndBuyerFlow"}
    passed = set()
    complete = False
    for line in lines:
        event = json.loads(line)
        if event["Action"] == "fail":
            raise ValueError("Cabinet tests failed")
        if event["Action"] == "pass" and event["Package"].endswith("/internal/cabinet"):
            if "Test" in event:
                passed.add(event["Test"])
            else:
                complete = True
    if not complete or not required <= passed:
        raise ValueError(f"Incomplete cabinet run, missing {sorted(required - passed)}")
    return len(passed)


def check_junit(source):
    cases = ET.parse(source).findall(".//testcase")
    if any(c.find("failure") is not None or c.find("error") is not None for c in cases):
        raise ValueError("Frontend tests failed")
    count = sum(c.find("skipped") is None for c in cases)
    if not count:
        raise ValueError("No executed frontend tests")
    return count


if __name__ == "__main__":
    kind, path = sys.argv[1:]
    with Path(path).open(encoding="utf-8") as report:
        count = {"cabinet": check_cabinet, "vitest": check_junit}[kind](report)
    print(f"{kind} passed {count} tests including subtests")
