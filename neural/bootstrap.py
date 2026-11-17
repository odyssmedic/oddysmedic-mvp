"""Entrena la demo solo si no existe checkpoint; después sirve inferencia."""
import os
from pathlib import Path
from .train import synthetic_dataset, train
from .server import main

if __name__ == "__main__":
    path = Path(os.environ.get("MODEL_PATH", "/models/lstm-demo.pt"))
    if not path.exists():
        train(synthetic_dataset(512, 48, 2026), path)
    main()
