// Prueba de que docs/openapi.yaml y los DTO de Go dicen lo mismo.
//
// Capa: contrato HTTP.
// Qué comprueba: que cada esquema de openapi.yaml tiene exactamente los mismos campos que su
// estructura de Go, y que los campos «required» del esquema son los que Go siempre envía.
// El front genera su cliente tipado desde ese archivo: si el YAML y el backend se separan,
// el front compilaría contra una API que no existe. Esta prueba lo detecta.
package dto_test

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"oddysmedic/internal/dto"
)

// esquemasYTipos empareja cada esquema de openapi.yaml con su estructura de Go.
var esquemasYTipos = map[string]any{
	"Error": dto.Error{}, "Salud": dto.Salud{}, "Estudiante": dto.Estudiante{},
	"Referencia": dto.Referencia{}, "Mundo": dto.Mundo{}, "Mundos": dto.Mundos{},
	"Territorio": dto.Territorio{}, "Territorios": dto.Territorios{}, "Paciente": dto.Paciente{},
	"Mision": dto.Mision{}, "Misiones": dto.Misiones{}, "ParadaDeRuta": dto.ParadaDeRuta{},
	"Competencia": dto.Competencia{}, "CambioDeCompetencia": dto.CambioDeCompetencia{},
	"MisionDetalle": dto.MisionDetalle{}, "IniciarSesion": dto.IniciarSesion{}, "Sesion": dto.Sesion{},
	"Opcion": dto.Opcion{}, "Dato": dto.Dato{}, "Variante": dto.Variante{}, "Eleccion": dto.Eleccion{},
	"Parada": dto.Parada{}, "EnviarIntento": dto.EnviarIntento{}, "OpcionResuelta": dto.OpcionResuelta{},
	"Correccion": dto.Correccion{}, "Intento": dto.Intento{}, "ParadaResuelta": dto.ParadaResuelta{},
	"ResumenDeSesion": dto.ResumenDeSesion{}, "FeedbackDeSesion": dto.FeedbackDeSesion{},
	"Resultado": dto.Resultado{}, "SiguienteCaso": dto.SiguienteCaso{},
	"IntentoDeHistorial": dto.IntentoDeHistorial{}, "ErrorRepetido": dto.ErrorRepetido{},
	"DecisionDelSistema": dto.DecisionDelSistema{}, "ConfianzaFrenteAAciertos": dto.ConfianzaFrenteAAciertos{},
	"AvanceDeTerritorio": dto.AvanceDeTerritorio{}, "ResumenDeProgreso": dto.ResumenDeProgreso{},
	"Progreso": dto.Progreso{}, "Hallazgo": dto.Hallazgo{}, "ConteoDeTabla": dto.ConteoDeTabla{},
	"Importacion": dto.Importacion{}, "Importaciones": dto.Importaciones{},
	"PerfilDemo": dto.PerfilDemo{}, "PerfilesDemo": dto.PerfilesDemo{}, "EntrarDemo": dto.EntrarDemo{},
	"EntradaDemo": dto.EntradaDemo{}, "Continuacion": dto.Continuacion{}, "Perla": dto.Perla{}, "EtapaDeDiagnostico": dto.EtapaDeDiagnostico{}, "EstadoDelAlumno": dto.EstadoDelAlumno{},
}

// documento es la parte de openapi.yaml que le interesa a esta prueba.
type documento struct {
	Components struct {
		Schemas map[string]struct {
			Type       string         `yaml:"type"`
			Required   []string       `yaml:"required"`
			Properties map[string]any `yaml:"properties"`
		} `yaml:"schemas"`
	} `yaml:"components"`
}

// leerOpenAPI localiza docs/openapi.yaml subiendo carpetas desde la de la prueba.
func leerOpenAPI(t *testing.T) documento {
	t.Helper()
	carpeta, err := os.Getwd()
	if err != nil {
		t.Fatalf("averiguar la carpeta actual: %v", err)
	}
	for nivel := 0; nivel < 8; nivel++ {
		contenido, err := os.ReadFile(filepath.Join(carpeta, "docs", "openapi.yaml"))
		if err == nil {
			var doc documento
			if err := yaml.Unmarshal(contenido, &doc); err != nil {
				t.Fatalf("docs/openapi.yaml no es un YAML válido: %v", err)
			}
			return doc
		}
		carpeta = filepath.Dir(carpeta)
	}
	t.Skip("se salta: no se encontró docs/openapi.yaml (vive en la raíz del proyecto, fuera de este repo)")
	return documento{}
}

// camposDe devuelve los nombres JSON de una estructura y cuáles se envían siempre (los que
// no llevan `omitempty`).
//
// Usa reflexión: el paquete reflect permite inspeccionar una estructura en tiempo de
// ejecución, igual que java.lang.reflect.
func camposDe(valor any) (todos, siempre []string) {
	tipo := reflect.TypeOf(valor)
	for i := 0; i < tipo.NumField(); i++ {
		nombre, opciones, _ := strings.Cut(tipo.Field(i).Tag.Get("json"), ",")
		todos = append(todos, nombre)
		if !strings.Contains(opciones, "omitempty") {
			siempre = append(siempre, nombre)
		}
	}
	sort.Strings(todos)
	sort.Strings(siempre)
	return todos, siempre
}

// TestOpenAPI_CoincideConLosDTO compara, esquema por esquema, el YAML con las estructuras.
func TestOpenAPI_CoincideConLosDTO(t *testing.T) {
	doc := leerOpenAPI(t)

	for nombre, tipo := range esquemasYTipos {
		t.Run(nombre, func(t *testing.T) {
			esquema, existe := doc.Components.Schemas[nombre]
			if !existe {
				t.Fatalf("openapi.yaml no tiene el esquema %s", nombre)
			}
			var propiedades []string
			for propiedad := range esquema.Properties {
				propiedades = append(propiedades, propiedad)
			}
			sort.Strings(propiedades)
			requeridos := append([]string(nil), esquema.Required...)
			sort.Strings(requeridos)

			todos, siempre := camposDe(tipo)
			if !reflect.DeepEqual(propiedades, todos) {
				t.Errorf("campos distintos.\n  openapi.yaml: %v\n  dto.go:       %v", propiedades, todos)
			}
			if !reflect.DeepEqual(requeridos, siempre) {
				t.Errorf("«required» no coincide con los campos sin omitempty.\n  openapi.yaml: %v\n  dto.go:       %v", requeridos, siempre)
			}
		})
	}

	// Y al revés: todo esquema de tipo objeto del YAML tiene su estructura en Go.
	for nombre, esquema := range doc.Components.Schemas {
		if _, emparejado := esquemasYTipos[nombre]; !emparejado && esquema.Type == "object" {
			t.Errorf("el esquema %s de openapi.yaml no tiene una estructura en dto.go (o falta en esta prueba)", nombre)
		}
	}
}
