package config

import "testing"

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
