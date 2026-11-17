#!/usr/bin/env python3
"""Consulta interna de solo lectura: sesión, intentos, EXP y dominio en PostgreSQL.

Usa Docker Compose local por defecto. INTERACTION_DATABASE_URL permite psql
externo. No consulta claves correctas, contenido clínico ni credenciales.
"""
import argparse
from datetime import datetime
import json
import os
from pathlib import Path
import subprocess
import sys
import time
import uuid

ROOT = Path(__file__).resolve().parents[1]
SQL = ROOT / "scripts/sql/interaction_status.sql"


def uuid_argument(value):
    try:
        return str(uuid.UUID(value))
    except ValueError:
        raise argparse.ArgumentTypeError("Se requiere un UUID válido") from None


def read_status(args):
    dsn = os.environ.get("INTERACTION_DATABASE_URL")
    command = ["psql", dsn] if dsn else ["docker", "compose", "exec", "-T", "postgres", "psql", "-U", "postgres", "-d", "learning"]
    command += ["-X", "-q", "-A", "-t", "-v", "ON_ERROR_STOP=1",
                "-v", "email=" + (args.email or "").strip().lower(),
                "-v", "student_id=" + (args.student or ""),
                "-v", "session_id=" + (args.session or "")]
    try:
        result = subprocess.run(command, cwd=ROOT, input=SQL.read_text(), text=True,
                                capture_output=True, timeout=15, check=False)
    except FileNotFoundError:
        raise RuntimeError("No se encontró docker/psql. Instálalo o configura INTERACTION_DATABASE_URL.") from None
    except subprocess.TimeoutExpired:
        raise RuntimeError("La consulta agotó el tiempo de espera.") from None
    if result.returncode:
        # Connection strings and subprocess arguments must not appear in errors.
        raise RuntimeError("No se pudo consultar PostgreSQL. Verifica los servicios locales y el acceso a la base learning.")
    if not result.stdout.strip():
        raise RuntimeError("No se encontró un estudiante o sesión con ese identificador.")
    return json.loads(result.stdout)


def display(status, previous=None):
    print("\nConsulta:", datetime.now().astimezone().isoformat(timespec="seconds"))
    print("Estudiante:", status["student_id"], "· EXP total:", status["total_exp"])
    session = status["session"]
    if session is None:
        print("Todavía no hay prácticas guardadas para esta cuenta.")
        return
    print("Sesión:", session["id"], "·", session["status"])
    print(f"Respuestas: {session['answered']}/{session['total_questions']} · Correctas: {session['correct']} · EXP de sesión: {session['exp']} (movimientos: {session['persisted_exp']})")
    print("Pregunta actual:", session["current_question_id"] or "ninguna")
    print(f"Presentaciones: {session['presentations']} · Decisiones: {session['decisions']} · Registros de idempotencia: {session['idempotency_records']}")
    print("Última respuesta:", session["last_answer_at"] or "sin respuestas")
    if previous:
        prior = previous.get("session")
        if prior and prior["id"] == session["id"]:
            print(f"Cambio desde la consulta anterior: respuestas {session['answered']-prior['answered']:+d}, EXP {session['exp']-prior['exp']:+d}")
        elif prior:
            print("Se seleccionó una sesión diferente; los contadores corresponden a la nueva práctica.")
    for axis in status["competencies"]:
        value = f"{axis['mastery']}%" if axis["mastery"] is not None else "sin evidencia"
        print(f"  {axis['competency']}: {axis['answers']} respuestas · {value} · {axis['difficulty']}")
    if status["recent_attempts"]:
        latest = status["recent_attempts"][0]
        print(f"Último intento: {latest['question_id']} · opción elegida {latest['option_id']} · {'correcto' if latest['correct'] else 'incorrecto'} · {latest['duration_ms']} ms")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    selector = parser.add_mutually_exclusive_group(required=True)
    selector.add_argument("--email", help="Correo de tu cuenta web; prioriza tu sesión activa, o la más reciente")
    selector.add_argument("--student", type=uuid_argument, help="UUID del estudiante")
    selector.add_argument("--session", type=uuid_argument, help="UUID de una sesión concreta")
    parser.add_argument("--watch", type=float, help="Repetir la consulta cada N segundos (mínimo 1)")
    parser.add_argument("--json", action="store_true", help="Salida JSON; con --watch genera un objeto por línea")
    args = parser.parse_args()
    if args.watch is not None and (not 1 <= args.watch <= 3600):
        parser.error("--watch debe estar entre 1 y 3600 segundos")
    previous = None
    try:
        while True:
            status = read_status(args)
            if args.json:
                print(json.dumps(status, ensure_ascii=False, indent=None if args.watch else 2), flush=True)
            else:
                display(status, previous)
                sys.stdout.flush()
            previous = status
            if args.watch is None:
                return 0
            time.sleep(args.watch)
    except KeyboardInterrupt:
        return 0
    except (RuntimeError, json.JSONDecodeError) as error:
        print(str(error), file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
