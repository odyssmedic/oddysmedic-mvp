#!/usr/bin/env python3
"""Prepara o recupera tu sesión local y guarda sus variables de Postman.

No envía respuestas. Recuperar una sesión activa evita duplicar rutas/sesiones
al repetir el comando. Solo se usan credenciales locales de demostración.
"""
import argparse
import json
import os
from pathlib import Path
import urllib.error
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
ENVIRONMENT = ROOT / "docs/postman/Odyss.live.postman_environment.json"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--base-url", default="http://localhost:8082")
    parser.add_argument("--cases", type=int, default=2)
    parser.add_argument("--questions-per-case", type=int, default=15)
    parser.add_argument("--mode", choices=["rules", "hybrid_lstm"], default="hybrid_lstm")
    args = parser.parse_args()
    environment = json.loads(ENVIRONMENT.read_text())
    values = {v["key"]: v["value"] for v in environment["values"]}
    token = os.environ.get("ODYSS_STUDENT_TOKEN", values["student_token"])

    def call(method, path, body=None):
        req = urllib.request.Request(args.base_url.rstrip("/") + "/api/v1" + path, method=method, data=json.dumps(body).encode() if body is not None else None, headers={"Authorization": "Bearer " + token, "Content-Type": "application/json"})
        try:
            with urllib.request.urlopen(req, timeout=30) as response:
                return json.load(response)
        except urllib.error.HTTPError as error:
            raise RuntimeError(f"HTTP {error.code}: {error.read().decode()}") from None

    sessions = call("GET", f"/students/{values['student_id']}/sessions?status=active")["items"]
    if sessions:
        session = call("GET", "/sessions/" + sessions[0]["id"])
    else:
        route = call("POST", "/routes", {"name": "Mi ruta viva con LSTM" if args.mode == "hybrid_lstm" else "Mi ruta viva con reglas", "mode": "custom", "initial_difficulty": "intermediate", "discipline_id": values["discipline_id"], "specialty_id": values["specialty_id"], "topic_id": values["topic_id"]})
        session = call("POST", f"/routes/{route['id']}/sessions", {"case_count": args.cases, "questions_per_case": args.questions_per_case, "recommendation_mode": args.mode})
    values.update({"learning_url": args.base_url, "route_id": session["route_id"], "session_id": session["id"], "question_id": (session.get("current_question") or {}).get("id", ""), "last_session_json": json.dumps(session, ensure_ascii=False), "case_count": str(session["case_count"]), "questions_per_case": str(session["questions_per_case"]), "recommendation_mode": session["recommendation_mode"]})
    environment["values"] = [{"key": k, "value": v, "enabled": True, "type": "default"} for k, v in values.items()]
    ENVIRONMENT.write_text(json.dumps(environment, indent=2, ensure_ascii=False) + "\n")
    print(json.dumps({"session_id": session["id"], "status": session["status"], "answered": session["answered"], "total_questions": session["total_questions"], "mode": session["recommendation_mode"], "neural_status": (session.get("recommendation", {}).get("neural") or {}).get("status"), "environment": str(ENVIRONMENT)}, indent=2))

if __name__ == "__main__":
    main()
