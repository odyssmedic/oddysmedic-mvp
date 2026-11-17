package learning

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"odyss/internal/platform"
)

func (a API) registerCatalog(m *http.ServeMux) {
	for _, kind := range []string{"disciplines", "specialties", "topics"} {
		handler := func(w http.ResponseWriter, r *http.Request) {
			req, err := http.NewRequestWithContext(r.Context(), "GET", a.App.Content.BaseURL+"/internal/catalog/"+kind+"?"+r.URL.RawQuery, nil)
			if err != nil {
				platform.Error(w, err)
				return
			}
			req.Header.Set("Authorization", "Bearer "+a.App.Content.Token)
			resp, err := a.App.Content.HTTP.Do(req)
			if err != nil {
				platform.Error(w, &platform.APIError{Status: 503, Code: "content_unavailable", Message: "El catálogo no está disponible. Intenta nuevamente"})
				return
			}
			defer resp.Body.Close()
			var out json.RawMessage
			if err = json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&out); err != nil {
				platform.Error(w, fmt.Errorf("catálogo inválido"))
				return
			}
			if resp.StatusCode >= 500 {
				platform.Error(w, &platform.APIError{Status: 503, Code: "content_unavailable", Message: "El catálogo no está disponible"})
				return
			}
			if resp.StatusCode == 401 || resp.StatusCode == 403 {
				platform.Error(w, fmt.Errorf("identidad interna de catálogo rechazada"))
				return
			}
			platform.JSON(w, resp.StatusCode, out)
		}
		m.HandleFunc("GET /api/v1/"+kind, handler)
		if kind != "topics" {
			m.HandleFunc("GET /api/v1/public/"+kind, handler)
		}
	}
}
