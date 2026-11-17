"""Entrenamiento reproducible offline. Nunca se entrena dentro de una respuesta.

Ejemplo: python -m neural.train --synthetic --output .tmp/lstm-demo.pt
Los checkpoints contienen pesos y metadatos; cargar pesos aleatorios como si
fueran un modelo entrenado está explícitamente excluido del servicio.
"""
from __future__ import annotations
import argparse
import hashlib
import json
import math
import os
import random
from pathlib import Path
import torch
from torch import nn
from .model import KnowledgeLSTM, COMPETENCIES, DIFFICULTIES, SCHEMA, encode, target_index


def synthetic_dataset(learners: int, length: int, seed: int) -> dict:
    """Simulador educativo, no pacientes ni respuestas clínicas inventadas.

    Cada alumno tiene aptitudes latentes distintas. La dificultad reduce la
    probabilidad de acierto y la práctica modifica lentamente su estado.
    """
    rng = random.Random(seed)
    sequences = []
    for learner in range(learners):
        ability = [rng.uniform(-1.8, 2.4) for _ in COMPETENCIES]
        events = []
        for _ in range(length):
            skill = rng.randrange(5)
            level = rng.randrange(3)
            success_probability = 1 / (1 + math.exp(-(ability[skill] + 1.2 - level * 1.2)))
            correct = rng.random() < success_probability
            events.append({"competency": COMPETENCIES[skill], "difficulty": DIFFICULTIES[level], "correct": correct, "duration_ms": rng.randint(3000, 90000), "demo": True})
            ability[skill] = min(3.5, ability[skill] + (.025 if correct else .055))
        sequences.append({"learner_key": f"synthetic-{learner}", "topic_key": "simulation", "events": events})
    return {"schema_version": SCHEMA, "source": "synthetic_demo", "sequences": sequences}


def split_learners(sequences: list[dict], seed: int) -> dict[str, list[dict]]:
    """Separar ALUMNOS completos evita fuga entre respuestas del mismo alumno."""
    groups = sorted({s["learner_key"] for s in sequences})
    if len(groups) < 10:
        raise ValueError("Se requieren al menos 10 alumnos con secuencias; un único alumno no permite evaluar generalización")
    random.Random(seed).shuffle(groups)
    train_end = max(1, int(len(groups) * .70))
    validation_end = max(train_end + 1, int(len(groups) * .85))
    keys = {"train": set(groups[:train_end]), "validation": set(groups[train_end:validation_end]), "test": set(groups[validation_end:])}
    return {name: [s for s in sequences if s["learner_key"] in members] for name, members in keys.items()}


def batch(sequences: list[dict]) -> tuple[torch.Tensor, torch.Tensor, torch.Tensor, torch.Tensor]:
    maximum = max(len(s["events"]) - 1 for s in sequences)
    x = torch.zeros((len(sequences), maximum, 10))
    index = torch.zeros((len(sequences), maximum), dtype=torch.long)
    y = torch.zeros((len(sequences), maximum))
    mask = torch.zeros((len(sequences), maximum), dtype=torch.bool)
    for i, sequence in enumerate(sequences):
        events = sequence["events"]
        for t in range(len(events) - 1):
            x[i, t] = torch.tensor(encode(events[t]))
            index[i, t] = target_index(events[t + 1])
            y[i, t] = float(events[t + 1]["correct"])
            mask[i, t] = True
    return x, index, y, mask


@torch.inference_mode()
def evaluate(model: KnowledgeLSTM, sequences: list[dict], baseline: list[float]) -> dict:
    model.eval()
    total, loss, brier, baseline_loss, baseline_brier = 0, 0.0, 0.0, 0.0, 0.0
    for start in range(0, len(sequences), 64):
        x, index, y, mask = batch(sequences[start:start + 64])
        selected = model(x).gather(2, index.unsqueeze(-1)).squeeze(-1)
        probabilities = selected.sigmoid()[mask]
        labels = y[mask]
        base = torch.tensor(baseline)[index][mask].clamp(1e-6, 1 - 1e-6)
        n = labels.numel()
        total += n
        loss += nn.functional.binary_cross_entropy_with_logits(selected[mask], labels, reduction="sum").item()
        brier += ((probabilities - labels) ** 2).sum().item()
        baseline_loss += nn.functional.binary_cross_entropy(base, labels, reduction="sum").item()
        baseline_brier += ((base - labels) ** 2).sum().item()
    if total == 0:
        raise ValueError("Partición sin pares de respuestas consecutivas")
    return {"events": total, "log_loss": loss / total, "brier": brier / total, "baseline_log_loss": baseline_loss / total, "baseline_brier": baseline_brier / total}


def train(dataset: dict, output: Path, epochs: int = 12, seed: int = 2026, hidden_size: int = 32, allow_fixtures: bool = False) -> dict:
    if dataset.get("schema_version") != SCHEMA:
        raise ValueError("schema_version incompatible")
    if epochs < 1 or epochs > 500 or hidden_size < 4 or hidden_size > 256:
        raise ValueError("epochs 1–500 y hidden_size 4–256")
    sequences = []
    for sequence in dataset.get("sequences", []):
        if not isinstance(sequence.get("learner_key"), str) or not sequence["learner_key"]:
            raise ValueError("learner_key obligatorio")
        events = sequence.get("events", [])
        if not isinstance(events, list) or len(events) < 2:
            continue
        if len(events) > 200:
            events = events[-200:]
        for event in events:
            encode(event)
        sequences.append({**sequence, "events": events})
    has_fixture = any(event.get("demo", False) for sequence in sequences for event in sequence["events"])
    source = dataset.get("source", "unknown")
    if source not in {"synthetic_demo", "real_attempts", "fixture_attempts", "mixed_real_and_fixture"}:
        raise ValueError("source desconocido; registrar el origen del dataset")
    if source != "synthetic_demo" and has_fixture and not allow_fixtures:
        raise ValueError("Dataset contiene fixtures; use --allow-fixtures solo para una demostración")
    if has_fixture and source == "real_attempts":
        source = "fixture_attempts"  # No permitir que datos demo se etiqueten como reales.
    torch.manual_seed(seed)
    torch.set_num_threads(2)
    parts = split_learners(sequences, seed)
    model = KnowledgeLSTM(hidden_size)
    optimizer = torch.optim.Adam(model.parameters(), lr=.005)
    criterion = nn.BCEWithLogitsLoss(reduction="none")
    counts, successes = [2] * 15, [1] * 15
    for sequence in parts["train"]:
        for event in sequence["events"][1:]:
            i = target_index(event)
            counts[i] += 1
            successes[i] += int(event["correct"])
    baseline = [successes[i] / counts[i] for i in range(15)]
    initial = evaluate(model, parts["validation"], baseline)
    best_loss, best_state, best_epoch = math.inf, None, 0
    curve = []
    rng = random.Random(seed)
    for epoch in range(epochs):
        model.train()
        shuffled = parts["train"][:]
        rng.shuffle(shuffled)
        for start in range(0, len(shuffled), 64):
            x, index, y, mask = batch(shuffled[start:start + 64])
            optimizer.zero_grad()
            logits = model(x).gather(2, index.unsqueeze(-1)).squeeze(-1)
            loss = criterion(logits, y)[mask].mean()
            loss.backward()  # Retropropagación a través del tiempo de las compuertas.
            nn.utils.clip_grad_norm_(model.parameters(), 1.0)
            optimizer.step()
        metrics = evaluate(model, parts["validation"], baseline)
        curve.append({"epoch": epoch + 1, **metrics})
        if metrics["log_loss"] < best_loss:
            best_loss, best_epoch = metrics["log_loss"], epoch + 1
            best_state = {k: v.detach().clone() for k, v in model.state_dict().items()}
    model.load_state_dict(best_state)
    canonical = json.dumps(dataset, sort_keys=True, separators=(",", ":")).encode()
    digest = hashlib.sha256(canonical).hexdigest()
    state_fingerprint = hashlib.sha256(b"".join(bytes(t.contiguous().view(torch.uint8).flatten().tolist()) for t in model.state_dict().values())).hexdigest()[:12]
    version = f"lstm-{source}-{state_fingerprint}"
    metadata = {"schema_version": SCHEMA, "model_version": version, "training_source": source, "trained": True, "hidden_size": hidden_size, "seed": seed, "epochs": epochs, "best_epoch": best_epoch, "dataset_sha256": digest, "learner_count": len({s['learner_key'] for s in sequences}), "partition_learners": {name: len({s['learner_key'] for s in rows}) for name, rows in parts.items()}, "initial_validation": initial, "validation": evaluate(model, parts["validation"], baseline), "test": evaluate(model, parts["test"], baseline), "learning_curve": curve, "educationally_validated": False, "torch_version": str(torch.__version__)}
    output.parent.mkdir(parents=True, exist_ok=True)
    temporary = output.with_suffix(output.suffix + ".tmp")
    torch.save({"state_dict": model.state_dict(), "metadata": metadata}, temporary)
    os.replace(temporary, output)
    output.with_suffix(".metrics.json").write_text(json.dumps(metadata, indent=2), encoding="utf-8")
    return metadata


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    origin = parser.add_mutually_exclusive_group(required=True)
    origin.add_argument("--synthetic", action="store_true")
    origin.add_argument("--dataset", type=Path)
    parser.add_argument("--output", required=True, type=Path)
    parser.add_argument("--epochs", type=int, default=12)
    parser.add_argument("--learners", type=int, default=512)
    parser.add_argument("--sequence-length", type=int, default=48)
    parser.add_argument("--seed", type=int, default=2026)
    parser.add_argument("--allow-fixtures", action="store_true")
    args = parser.parse_args()
    if args.synthetic and (args.learners < 10 or args.learners > 10000 or args.sequence_length < 2 or args.sequence_length > 200):
        parser.error("learners 10–10000; sequence-length 2–200")
    dataset = synthetic_dataset(args.learners, args.sequence_length, args.seed) if args.synthetic else json.loads(args.dataset.read_text())
    metadata = train(dataset, args.output, args.epochs, args.seed, allow_fixtures=args.allow_fixtures)
    print(json.dumps({key: metadata[key] for key in ["model_version", "training_source", "learner_count", "best_epoch", "initial_validation", "validation", "test"]}, indent=2))

if __name__ == "__main__":
    main()
