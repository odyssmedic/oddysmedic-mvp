package main

import (
	"bytes"
	"strings"
	"testing"

	"oddysmedic/internal/pruebas"
)

// TestEjecutar_PideConfirmacionAntesDeBorrar: la CLI no borra nada salvo que se escriba
// REINICIAR (o se pase -si). Tabla de casos: lo que se teclea, los argumentos y si el alumno
// de prueba debe seguir existiendo.
func TestEjecutar_PideConfirmacionAntesDeBorrar(t *testing.T) {
	casos := []struct {
		nombre        string
		argumentos    []string
		teclado       string
		debeSeguir    bool
		textoEsperado string
	}{
		{"sin escribir nada cancela", nil, "\n", true, "Cancelado"},
		{"otra palabra cancela", nil, "si\n", true, "Cancelado"},
		{"en minúscula cancela", nil, "reiniciar\n", true, "Cancelado"},
		{"REINICIAR borra", nil, "REINICIAR\n", false, "Listo."},
		{"-si borra sin preguntar", []string{"-si"}, "", false, "Listo."},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			base := pruebas.NuevaBase(t)
			t.Setenv("DATABASE_URL", base.URL)
			base.Ejecutar(t, `INSERT INTO estudiante (id) VALUES (gen_random_uuid())`)

			var salida, errores bytes.Buffer
			codigo := ejecutar(caso.argumentos, strings.NewReader(caso.teclado), &salida, &errores)
			if codigo != salidaCorrecta {
				t.Fatalf("código de salida %d; errores: %s", codigo, errores.String())
			}
			if !strings.Contains(salida.String(), caso.textoEsperado) {
				t.Errorf("la salida debía contener %q y es:\n%s", caso.textoEsperado, salida.String())
			}
			if !strings.Contains(salida.String(), "1 estudiantes") {
				t.Errorf("debía avisar de lo que borraría (1 estudiantes):\n%s", salida.String())
			}
			var alumnos int
			base.Valor(t, []any{&alumnos}, `SELECT count(*) FROM estudiante`)
			if (alumnos == 1) != caso.debeSeguir {
				t.Errorf("alumnos tras ejecutar: %d; debía seguir: %v", alumnos, caso.debeSeguir)
			}
		})
	}
}

// TestEjecutar_SinBaseNoHaceNada: sin DATABASE_URL termina con el código de mal uso.
func TestEjecutar_SinBaseNoHaceNada(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	var salida, errores bytes.Buffer
	if codigo := ejecutar([]string{"-si"}, strings.NewReader(""), &salida, &errores); codigo != salidaMalUso {
		t.Errorf("código de salida %d; se esperaba %d", codigo, salidaMalUso)
	}
}

// TestDescribirBase_NoMuestraLaContrasena: la dirección que se imprime no filtra la clave.
func TestDescribirBase_NoMuestraLaContrasena(t *testing.T) {
	obtenida := describirBase("postgres://oddys:secreta@localhost:54330/oddysmedic?sslmode=disable")
	if obtenida != "localhost:54330/oddysmedic" {
		t.Errorf("describirBase = %q", obtenida)
	}
}
