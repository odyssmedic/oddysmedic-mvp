"""Pruebas del aprendizaje temporal, el aislamiento y el contrato HTTP."""
import json
import tempfile
import threading
import unittest
import urllib.error
import urllib.request
from http.server import ThreadingHTTPServer
from pathlib import Path
import torch
from .model import KnowledgeLSTM, encode
from .server import handler, load_checkpoint
from .train import batch, split_learners, synthetic_dataset, train


class NeuralTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        torch.set_num_threads(2)

    def test_encoding_and_no_future_label_in_input(self):
        first = {"competency": "diagnosis", "difficulty": "basic", "correct": True, "duration_ms": 2000}
        second = {"competency": "treatment_dosing", "difficulty": "advanced", "correct": False, "duration_ms": 3000}
        x, index, y, mask = batch([{"events": [first, second]}])
        self.assertEqual(x[0, 0].tolist(), torch.tensor(encode(first)).tolist())
        self.assertEqual(index[0, 0].item(), 11)
        self.assertEqual(y[0, 0].item(), 0)
        self.assertTrue(mask[0, 0].item())
        with self.assertRaises(ValueError):
            encode({**first, "correct": "false"})

    def test_split_by_learner_not_by_response(self):
        data = synthetic_dataset(20, 8, 9)
        data["sequences"].append({**data["sequences"][0], "topic_key": "another-topic"})
        parts = split_learners(data["sequences"], 9)
        sets = [{s["learner_key"] for s in rows} for rows in parts.values()]
        self.assertFalse(sets[0] & sets[1] or sets[1] & sets[2] or sets[0] & sets[2])

    def test_stateless_predictions_and_history_sensitivity(self):
        torch.manual_seed(3)
        model = KnowledgeLSTM()
        success = [{"competency": "treatment_dosing", "difficulty": "basic", "correct": True, "duration_ms": 1000}] * 5
        failure = [{**success[0], "correct": False}] * 5
        one, trace = model.predict(success)
        other, _ = model.predict(failure)
        again, _ = model.predict(success)
        self.assertEqual(one, again)
        self.assertNotEqual(one, other)
        self.assertTrue(0 < trace["forget_gate_mean"] < 1)
        for levels in one.values():
            self.assertTrue(all(0 <= p <= 1 for p in levels.values()))

    def test_training_checkpoint_and_http(self):
        with tempfile.TemporaryDirectory() as folder:
            path = Path(folder) / "model.pt"
            metadata = train(synthetic_dataset(128, 24, 2026), path, epochs=5)
            self.assertTrue(metadata["trained"])
            self.assertLess(metadata["validation"]["log_loss"], metadata["initial_validation"]["log_loss"])
            model, loaded = load_checkpoint(path)
            self.assertEqual(loaded["model_version"], metadata["model_version"])
            server = ThreadingHTTPServer(("127.0.0.1", 0), handler(model, loaded, "token"))
            thread = threading.Thread(target=server.serve_forever, daemon=True)
            thread.start()
            try:
                url = f"http://127.0.0.1:{server.server_port}/internal/predict"
                body = {"events": [], "expected_model_version": metadata["model_version"]}
                request = urllib.request.Request(url, json.dumps(body).encode(), {"Authorization": "Bearer token", "Content-Type": "application/json"})
                with urllib.request.urlopen(request) as response:
                    result = json.load(response)
                self.assertEqual(result["history_length"], 0)
                self.assertEqual(len(result["probabilities"]), 5)
                body["expected_model_version"] = "different"
                request = urllib.request.Request(url, json.dumps(body).encode(), {"Authorization": "Bearer token"})
                with self.assertRaises(urllib.error.HTTPError) as caught:
                    urllib.request.urlopen(request)
                self.assertEqual(caught.exception.code, 409)
                with self.assertRaises(urllib.error.HTTPError) as caught:
                    urllib.request.urlopen(urllib.request.Request(url, b"{}"))
                self.assertEqual(caught.exception.code, 401)
            finally:
                server.shutdown()
                server.server_close()
                thread.join()

    def test_reject_insufficient_students_for_real_training(self):
        data = synthetic_dataset(1, 10, 2)
        data["source"] = "fixture_attempts"
        with tempfile.TemporaryDirectory() as folder:
            with self.assertRaisesRegex(ValueError, "fixtures"):
                train(data, Path(folder) / "model.pt")
            with self.assertRaisesRegex(ValueError, "10 alumnos"):
                train(data, Path(folder) / "model.pt", allow_fixtures=True)

if __name__ == "__main__":
    unittest.main()
