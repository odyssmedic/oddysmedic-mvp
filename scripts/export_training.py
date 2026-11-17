#!/usr/bin/env python3
"""Exporta secuencias educativas sin texto clínico ni nombres de estudiantes."""
import argparse
import json
import os
import urllib.request
from pathlib import Path

if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--base-url", default="http://localhost:8082")
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    token = os.environ.get("ODYSS_ADMIN_TOKEN", "local-admin-token")
    request = urllib.request.Request(args.base_url.rstrip("/") + "/api/v1/admin/training-data", headers={"Authorization": "Bearer " + token})
    with urllib.request.urlopen(request, timeout=30) as response:
        dataset = json.load(response)
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(json.dumps(dataset, indent=2), encoding="utf-8")
    print(json.dumps({"source": dataset["source"], "events": dataset["event_count"], "sequences": len(dataset["sequences"])}))
