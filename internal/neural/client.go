// Package neural conecta Go con el servicio neuronal sin enviar contenido
// clínico, claves de respuestas ni nombres de estudiantes.
package neural

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type Event struct {
	Competency string `json:"competency"`
	Difficulty string `json:"difficulty"`
	Correct    bool   `json:"correct"`
	DurationMS int64  `json:"duration_ms"`
}
type Prediction struct {
	ModelVersion   string                        `json:"model_version"`
	TrainingSource string                        `json:"training_source"`
	HistoryLength  int                           `json:"history_length"`
	Probabilities  map[string]map[string]float64 `json:"probabilities"`
	Trace          map[string]float64            `json:"trace"`
}
type Predictor interface {
	Predict([]Event, string) (Prediction, error)
}
type Client struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

func (c *Client) request(method, path string, body any, target any) error {
	var encoded []byte
	var err error
	if body != nil {
		encoded, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	req, err := http.NewRequest(method, c.BaseURL+path, bytes.NewReader(encoded))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("servicio LSTM no disponible: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("servicio LSTM respondió HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(target)
}
func (c *Client) Predict(events []Event, version string) (Prediction, error) {
	var out Prediction
	err := c.request("POST", "/internal/predict", map[string]any{"events": events, "expected_model_version": version}, &out)
	return out, err
}
func (c *Client) Metadata() (map[string]any, error) {
	out := map[string]any{}
	err := c.request("GET", "/internal/model", nil, &out)
	return out, err
}
