#!/usr/bin/env python3
"""Sincroniza solo los recursos Odyss administrados por este repositorio.

Alternativa a MCP: usa POSTMAN_API_KEY exclusivamente desde el entorno; nunca
la imprime ni la almacena. --dry-run valida los archivos sin conexión ni cambios.
"""
from __future__ import annotations
import argparse
import json
import os
from pathlib import Path
import urllib.error
import urllib.parse
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
COLLECTIONS = ["Odyss.live.postman_collection.json", "Odyss.postman_collection.json", "Odyss.admin.postman_collection.json"]
ENVIRONMENTS = ["Odyss.live.postman_environment.json", "Odyss.local.postman_environment.json"]
API = "https://api.postman.com"


def api(method: str, path: str, token: str, body=None):
    request = urllib.request.Request(API + path, data=json.dumps(body).encode() if body is not None else None, headers={"X-Api-Key": token, "Content-Type": "application/json"}, method=method)
    try:
        with urllib.request.urlopen(request, timeout=30) as response:
            return json.load(response)
    except urllib.error.HTTPError as error:
        # No imprimir cuerpo ni encabezados: pueden contener datos del workspace.
        raise RuntimeError(f"Postman API {method} {path}: HTTP {error.code}") from None


def unique_named(items, name):
    matches = [item for item in items if item.get("name", "").casefold() == name.casefold()]
    if len(matches) > 1:
        raise RuntimeError(f"Hay varios recursos llamados {name}; desambiguar antes de sincronizar")
    return matches[0] if matches else None


def documents():
    collections = [json.loads((ROOT / "docs/postman" / name).read_text()) for name in COLLECTIONS]
    environments = [json.loads((ROOT / "docs/postman" / name).read_text()) for name in ENVIRONMENTS]
    for collection in collections:
        if not collection.get("info", {}).get("name") or not collection.get("item"):
            raise ValueError("Colección inválida")
    for environment in environments:
        if any("POSTMAN_API_KEY" in value["key"].upper() for value in environment["values"]):
            raise ValueError("La API key de Postman no pertenece a un entorno compartido")
    return collections, environments


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--workspace", default="odyss")
    parser.add_argument("--workspace-id", help="Usar un workspace existente cuando hay nombres duplicados")
    parser.add_argument("--dry-run", action="store_true")
    args = parser.parse_args()
    collections, environments = documents()
    if args.dry_run:
        print(json.dumps({"workspace": args.workspace, "collections": [c["info"]["name"] for c in collections], "environments": [e["name"] for e in environments], "remote_changes": False}, indent=2, ensure_ascii=False))
        return
    token = os.environ.get("POSTMAN_API_KEY")
    if not token:
        parser.error("POSTMAN_API_KEY no configurada. Usar MCP conectado o configurar la credencial en el entorno; no pegarla en el chat.")
    if args.workspace_id:
        workspace_id = args.workspace_id
        info = api("GET", "/workspaces/" + urllib.parse.quote(workspace_id, safe=""), token)["workspace"]
        if info.get("name", "").casefold() != args.workspace.casefold():
            raise RuntimeError("workspace-id no corresponde al nombre solicitado")
    else:
        found = unique_named(api("GET", "/workspaces", token).get("workspaces", []), args.workspace)
        if found:
            workspace_id = found["id"]
        else:
            created = api("POST", "/workspaces", token, {"workspace": {"name": args.workspace, "type": "personal", "description": "Odyss: sesión viva, documentación y recomendación LSTM."}})
            workspace_id = created["workspace"]["id"]
        info = api("GET", "/workspaces/" + workspace_id, token)["workspace"]
    # No subir tokens y un historial local a un workspace público por accidente.
    if info.get("type") == "public" or info.get("visibility") == "public":
        raise RuntimeError("El workspace es público; usar un workspace personal/interno para estas variables de desarrollo")
    result = {"workspace_id": workspace_id, "workspace_name": info["name"], "collections": [], "environments": []}
    for collection in collections:
        name = collection["info"]["name"]
        existing = unique_named(info.get("collections", []), name)
        if existing:
            resource_id = existing.get("uid") or existing["id"]
            response = api("PUT", "/collections/" + resource_id, token, {"collection": collection})
        else:
            response = api("POST", "/collections?workspace=" + workspace_id, token, {"collection": collection})
        result["collections"].append(response["collection"])
    for environment in environments:
        name = environment["name"]
        existing = unique_named(info.get("environments", []), name)
        values = environment["values"]
        if existing:
            resource_id = existing.get("uid") or existing["id"]
            remote = api("GET", "/environments/" + resource_id, token)["environment"]
            managed = {item["key"] for item in values}
            values += [item for item in remote.get("values", []) if item["key"] not in managed]
            response = api("PUT", "/environments/" + resource_id, token, {"environment": {"name": name, "values": values}})
        else:
            response = api("POST", "/environments?workspace=" + workspace_id, token, {"environment": {"name": name, "values": values}})
        result["environments"].append(response["environment"])
    (ROOT / ".postman-sync.json").write_text(json.dumps(result, indent=2))
    print(json.dumps(result, indent=2, ensure_ascii=False))

if __name__ == "__main__":
    main()
