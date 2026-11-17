"""Microservicio HTTP de inferencia: no tiene acceso a ninguna base de datos.

GET /internal/model muestra origen, particiones y métricas del modelo cargado.
POST /internal/predict recibe eventos educativos, nunca texto clínico ni claves.
El checkpoint se carga una vez; entrenar/reemplazar exige reiniciar el proceso.
"""
from __future__ import annotations
import hmac
import json
import logging
import os
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
import torch
from .model import KnowledgeLSTM, SCHEMA, validate_event

LOG = logging.getLogger("odyss.lstm")
MAX_BODY = 256 * 1024
CAPACITY = threading.BoundedSemaphore(1)
torch.set_num_threads(1)


def load_checkpoint(path: Path) -> tuple[KnowledgeLSTM, dict]:
    checkpoint = torch.load(path, map_location="cpu", weights_only=True)
    metadata = checkpoint["metadata"]
    if metadata.get("schema_version") != SCHEMA or metadata.get("trained") is not True or not metadata.get("model_version"):
        raise ValueError("Checkpoint incompatible o sin entrenamiento")
    if metadata.get("training_source") not in {"synthetic_demo", "real_attempts", "fixture_attempts", "mixed_real_and_fixture"}:
        raise ValueError("Origen del modelo desconocido")
    model = KnowledgeLSTM(metadata["hidden_size"])
    model.load_state_dict(checkpoint["state_dict"])
    if not all(torch.isfinite(weight).all().item() for weight in model.parameters()):
        raise ValueError("Pesos no finitos")
    model.eval()
    return model, metadata


def handler(model: KnowledgeLSTM | None, metadata: dict | None, token: str) -> type[BaseHTTPRequestHandler]:
    class Handler(BaseHTTPRequestHandler):
        def log_message(self, fmt: str, *args) -> None:
            LOG.info("http %s", fmt % args)

        def respond(self, status: int, body: dict) -> None:
            encoded = json.dumps(body, allow_nan=False).encode()
            self.send_response(status)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(encoded)))
            self.end_headers()
            self.wfile.write(encoded)

        def authorized(self) -> bool:
            valid = hmac.compare_digest(self.headers.get("Authorization", ""), "Bearer " + token)
            if not valid:
                self.respond(401, {"error": "Token de servicio inválido"})
            return valid

        def do_GET(self) -> None:
            if self.path == "/health/live":
                self.respond(200, {"status": "ok"})
            elif self.path == "/health/ready":
                self.respond(200 if model else 503, {"status": "ok" if model else "model_unavailable"})
            elif self.path == "/internal/model" and self.authorized():
                if model is None:
                    self.respond(503, {"error": "Modelo no disponible"})
                else:
                    self.respond(200, metadata)
            elif self.path != "/internal/model":
                self.respond(404, {"error": "Endpoint no encontrado"})

        def do_POST(self) -> None:
            if self.path != "/internal/predict":
                self.respond(404, {"error": "Endpoint no encontrado"})
                return
            if not self.authorized():
                return
            if model is None:
                self.respond(503, {"error": "Modelo no disponible"})
                return
            if not CAPACITY.acquire(blocking=False):
                self.respond(503, {"error": "Servicio ocupado"})
                return
            try:
                self.connection.settimeout(5)
                length = int(self.headers.get("Content-Length", "0"))
                if length < 1 or length > MAX_BODY:
                    self.respond(413, {"error": "Cuerpo vacío o demasiado grande"})
                    return
                body = json.loads(self.rfile.read(length))
                if not isinstance(body, dict) or set(body) - {"events", "expected_model_version"}:
                    raise ValueError("Objeto de predicción inválido")
                expected = body.get("expected_model_version", "")
                if expected and expected != metadata["model_version"]:
                    self.respond(409, {"error": "Versión distinta a la fijada por la sesión"})
                    return
                events = body.get("events")
                if not isinstance(events, list) or len(events) > 200:
                    raise ValueError("events debe contener entre 0 y 200 respuestas")
                for event in events:
                    validate_event(event)
                probabilities, trace = model.predict(events)
                self.respond(200, {"model_version": metadata["model_version"], "training_source": metadata["training_source"], "history_length": len(events), "probabilities": probabilities, "trace": trace})
            except (ValueError, TypeError, KeyError, json.JSONDecodeError) as error:
                self.respond(400, {"error": str(error)})
            except Exception:
                LOG.exception("inference_failed")
                self.respond(500, {"error": "Error de inferencia"})
            finally:
                CAPACITY.release()
    return Handler


def main() -> None:
    if os.environ.get("APP_ENV") == "production":
        token = os.environ.get("LSTM_SERVICE_TOKEN", "")
        if len(token) < 32 or token.startswith("local-") or "replace" in token.lower():
            raise ValueError("LSTM_SERVICE_TOKEN must be a random secret of at least 32 characters")
    logging.basicConfig(level=logging.INFO, format='%(asctime)s %(levelname)s %(message)s')
    torch.set_num_threads(1)
    path = Path(os.environ.get("MODEL_PATH", "/models/lstm-demo.pt"))
    model, metadata = None, None
    try:
        model, metadata = load_checkpoint(path)
        LOG.info("model_loaded version=%s source=%s", metadata["model_version"], metadata["training_source"])
    except Exception:
        LOG.exception("model_unavailable: las solicitudes Go utilizarán fallback")
    server = ThreadingHTTPServer((os.environ.get("HOST", "0.0.0.0"), int(os.environ.get("PORT", "8083"))), handler(model, metadata, os.environ.get("LSTM_SERVICE_TOKEN", "local-lstm-token")))
    server.daemon_threads = True
    server.serve_forever()

if __name__ == "__main__":
    main()
