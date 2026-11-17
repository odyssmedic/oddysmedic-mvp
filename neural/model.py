"""Deep Knowledge Tracing compacto con una probabilidad por competencia/nivel.

Entrada por respuesta: 5 competencias + acierto + 3 dificultades + duración = 10.
Salida: 5 × 3 logits. Durante entrenamiento solo supervisamos la posición de la
PRÓXIMA pregunta observada, sin incluir su respuesta entre las entradas.
"""
from __future__ import annotations

import math
from typing import Any
import torch
from torch import nn

COMPETENCIES = (
    "initial_assessment", "diagnosis", "tests_reasoning",
    "treatment_dosing", "safety_adverse_effects",
)
DIFFICULTIES = ("basic", "intermediate", "advanced")
SCHEMA = "dkt-v1"
INPUT_SIZE = 10
OUTPUT_SIZE = 15


def validate_event(event: dict[str, Any]) -> None:
    if not isinstance(event, dict):
        raise ValueError("Cada evento debe ser un objeto")
    if event.get("competency") not in COMPETENCIES:
        raise ValueError("Competencia inválida")
    if event.get("difficulty") not in DIFFICULTIES:
        raise ValueError("Dificultad inválida")
    if not isinstance(event.get("correct"), bool):
        raise ValueError("correct debe ser booleano")
    duration = event.get("duration_ms", 0)
    if not isinstance(duration, (int, float)) or isinstance(duration, bool) or not math.isfinite(duration) or duration < 0:
        raise ValueError("duration_ms debe ser un número finito no negativo")


def encode(event: dict[str, Any]) -> list[float]:
    """La misma codificación se reutiliza en entrenamiento e inferencia."""
    validate_event(event)
    vector = [0.0] * INPUT_SIZE
    vector[COMPETENCIES.index(event["competency"])] = 1.0
    vector[5] = float(event["correct"])
    vector[6 + DIFFICULTIES.index(event["difficulty"])] = 1.0
    vector[9] = math.log1p(min(event.get("duration_ms", 0), 300_000)) / math.log1p(300_000)
    return vector


def target_index(event: dict[str, Any]) -> int:
    return COMPETENCIES.index(event["competency"]) * 3 + DIFFICULTIES.index(event["difficulty"])


class KnowledgeLSTM(nn.Module):
    """h recuerda patrones recientes; c conserva información a más largo plazo.

    nn.LSTM implementa compuertas de entrada, olvido y salida, además del
    candidato de memoria. PyTorch calcula sus gradientes durante backward().
    La capa lineal convierte h en 15 logits de respuesta correcta.
    """
    def __init__(self, hidden_size: int = 32) -> None:
        super().__init__()
        self.hidden_size = hidden_size
        self.lstm = nn.LSTM(INPUT_SIZE, hidden_size, batch_first=True)
        self.output = nn.Linear(hidden_size, OUTPUT_SIZE)

    def forward(self, sequence: torch.Tensor) -> torch.Tensor:
        hidden, _ = self.lstm(sequence)
        return self.output(hidden)

    @torch.inference_mode()
    def predict(self, events: list[dict[str, Any]]) -> tuple[dict, dict]:
        self.eval()
        # El estado se calcula para esta solicitud; jamás se reutiliza entre alumnos.
        rows = [encode(event) for event in events] or [[0.0] * INPUT_SIZE]
        inputs = torch.tensor([rows], dtype=torch.float32)
        hidden, (h, c) = self.lstm(inputs)
        probabilities = torch.sigmoid(self.output(hidden[:, -1])).squeeze(0).tolist()
        result = {
            competency: {difficulty: probabilities[i * 3 + j] for j, difficulty in enumerate(DIFFICULTIES)}
            for i, competency in enumerate(COMPETENCIES)
        }
        # Inspección pedagógica del último paso. El orden de PyTorch es i,f,g,o.
        if len(rows) > 1:
            _, (previous_h, previous_c) = self.lstm(inputs[:, :-1])
        else:
            previous_h = torch.zeros((1, 1, self.hidden_size))
            previous_c = torch.zeros_like(previous_h)
        gates = (
            nn.functional.linear(inputs[:, -1], self.lstm.weight_ih_l0, self.lstm.bias_ih_l0)
            + nn.functional.linear(previous_h[0], self.lstm.weight_hh_l0, self.lstm.bias_hh_l0)
        )
        input_gate, forget_gate, candidate, output_gate = gates.chunk(4, dim=-1)
        trace = {
            "input_gate_mean": input_gate.sigmoid().mean().item(),
            "forget_gate_mean": forget_gate.sigmoid().mean().item(),
            "output_gate_mean": output_gate.sigmoid().mean().item(),
            "candidate_mean": candidate.tanh().mean().item(),
            "hidden_norm": h.norm().item(),
            "cell_norm": c.norm().item(),
        }
        return result, trace
