package config

import (
	"strings"
	"testing"
)

// TestCargar_SoloMisionesAdaptablesPorDefecto: la política «solo misiones adaptables» está
// activada por defecto en demo, desactivada en prod, y la variable SOLO_MISIONES_ADAPTABLES manda
// sobre el valor por defecto en cualquier entorno.
func TestCargar_SoloMisionesAdaptablesPorDefecto(t *testing.T) {
	casos := []struct {
		nombre   string
		entorno  string
		variable string
		esperado bool
	}{
		{"demo sin variable: activada", EntornoDemo, "", true},
		{"prod sin variable: desactivada", EntornoProd, "", false},
		{"demo con false: desactivada", EntornoDemo, "false", false},
		{"prod con true: activada", EntornoProd, "true", true},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://x@localhost/x")
			t.Setenv("ENTORNO", caso.entorno)
			t.Setenv("SOLO_MISIONES_ADAPTABLES", caso.variable)
			cfg, err := Cargar()
			if err != nil {
				t.Fatalf("Cargar: %v", err)
			}
			if cfg.SoloMisionesAdaptables != caso.esperado {
				t.Errorf("SoloMisionesAdaptables = %v; se esperaba %v", cfg.SoloMisionesAdaptables, caso.esperado)
			}
		})
	}
	t.Run("valor inválido da error", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "postgres://x@localhost/x")
		t.Setenv("SOLO_MISIONES_ADAPTABLES", "quizas")
		if _, err := Cargar(); err == nil {
			t.Error("debía fallar con un valor que no es verdadero ni falso")
		}
	})
}

// TestCargar_PuertoDeLaPlataforma: PORT (Render) manda sobre PUERTO; sin ninguna, 8080.
func TestCargar_PuertoDeLaPlataforma(t *testing.T) {
	casos := []struct {
		nombre, port, puerto, esperado string
	}{
		{"sin ninguna", "", "", "8080"},
		{"solo PUERTO", "", "9001", "9001"},
		{"solo PORT", "10000", "", "10000"},
		{"PORT manda", "10000", "9001", "10000"},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://x@localhost/x")
			t.Setenv("PORT", caso.port)
			t.Setenv("PUERTO", caso.puerto)
			cfg, err := Cargar()
			if err != nil {
				t.Fatalf("Cargar: %v", err)
			}
			if cfg.Puerto != caso.esperado {
				t.Errorf("Puerto = %q; se esperaba %q", cfg.Puerto, caso.esperado)
			}
		})
	}
}

// TestCargar_OrigenesCORS: sin variable solo localhost; con ella, la lista sin barras finales ni
// mayúsculas; un patrón de preview demasiado amplio detiene el arranque.
func TestCargar_OrigenesCORS(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x@localhost/x")

	t.Setenv("CORS_ORIGENES", "")
	t.Setenv("CORS_PATRON_PREVIEW", "")
	cfg, err := Cargar()
	if err != nil {
		t.Fatalf("Cargar: %v", err)
	}
	if got := strings.Join(cfg.OrigenesCORS, ","); got != "http://localhost:5173,http://127.0.0.1:5173" {
		t.Errorf("sin variable, orígenes = %q; debían ser solo los locales", got)
	}

	t.Setenv("CORS_ORIGENES", "https://App.vercel.app/ , http://localhost:5173")
	t.Setenv("CORS_PATRON_PREVIEW", "https://oddysmedic-mvp-*-equipo.vercel.app")
	cfg, err = Cargar()
	if err != nil {
		t.Fatalf("Cargar: %v", err)
	}
	if got := strings.Join(cfg.OrigenesCORS, ","); got != "https://app.vercel.app,http://localhost:5173" {
		t.Errorf("orígenes = %q", got)
	}
	if len(cfg.PatronesCORS) != 1 {
		t.Errorf("patrones = %v", cfg.PatronesCORS)
	}

	for _, amplio := range []string{"*", "https://*.vercel.app", "http://app-*.vercel.app", "https://app.*.app"} {
		t.Setenv("CORS_PATRON_PREVIEW", amplio)
		if _, err := Cargar(); err == nil {
			t.Errorf("el patrón %q debía rechazarse", amplio)
		}
	}
}
