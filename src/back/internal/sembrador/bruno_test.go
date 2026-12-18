package sembrador_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"oddysmedic/internal/config"
	"oddysmedic/internal/model"
	"oddysmedic/internal/pruebas"
	"oddysmedic/internal/repository"
	"oddysmedic/internal/sembrador"
	"oddysmedic/internal/service"
)

// semillaDeLaDemo es la semilla con la que se siembra a Bruno en la demo (el valor por defecto de
// cmd/sembrar_bruno). Se eligió entre 70 semillas porque da un perfil coherente: Formulación
// diagnóstica alta (el banco solo tiene 3 paradas de esa competencia visibles) y Manejo terapéutico bajo.
const semillaDeLaDemo = 37

// diagnosticoDeLaDemo es la duración del diagnóstico de inicio con la que se siembra a Bruno (DIAGNOSTICO_MISIONES).
const diagnosticoDeLaDemo = 5

// hoyDePrueba es la fecha de referencia fija de las pruebas (un viernes a media tarde).
var hoyDePrueba = time.Date(2026, time.March, 20, 16, 0, 0, 0, time.Local)

// sembrarEnBaseNueva carga el banco real en una base de prueba y siembra a Bruno con las opciones dadas.
func sembrarEnBaseNueva(t *testing.T, semilla int64) (*pruebas.Base, sembrador.Resumen) {
	t.Helper()
	base, resumen, err := intentarSembrar(t, semilla)
	if err != nil {
		t.Fatalf("sembrar a Bruno: %v", err)
	}
	return base, *resumen
}

func intentarSembrar(t *testing.T, semilla int64) (*pruebas.Base, *sembrador.Resumen, error) {
	t.Helper()
	base := pruebas.NuevaBase(t)
	importador := service.NuevoImportacionService(base.BD, repository.NuevoImportacionPG(base.BD), repository.NuevoCargaPG(base.BD))
	importacion, err := importador.Ejecutar(context.Background(), service.SolicitudDeImportacion{
		Archivo: "banco.xlsx", Contenido: pruebas.LeerBanco(t), Modo: model.ModoCargar, Entorno: config.EntornoDemo,
	})
	if err != nil || importacion.Estado != model.ImportacionCargada {
		t.Fatalf("cargar el banco: estado %q, error %v", importacion.Estado, err)
	}
	// El banco de examen de ejemplo también está en la demo: quien falla juega las preguntas de refuerzo.
	examen, err := importador.Ejecutar(context.Background(), service.SolicitudDeImportacion{
		Archivo: "banco_examen_ejemplo.xlsx", Contenido: pruebas.LeerBancoDeExamen(t), Modo: model.ModoCargar, Entorno: config.EntornoDemo,
	})
	if err != nil || examen.Estado != model.ImportacionCargada {
		t.Fatalf("cargar el banco de examen: estado %q, error %v", examen.Estado, err)
	}
	reloj := sembrador.NuevoRelojSimulado(hoyDePrueba)
	deps := sembrador.Construir(base.BD, repository.PoliticaDeVisibilidad{SoloAdaptables: true}, diagnosticoDeLaDemo, reloj)
	resumen, err := sembrador.SembrarBruno(context.Background(), deps, sembrador.OpcionesPorDefecto(semilla, hoyDePrueba))
	return base, &resumen, err
}

// TestSembrarBruno_HistoriaCreible comprueba, con el banco real, que Bruno cumple el perfil pedido:
//   - entre 12 y 15 misiones completadas, TODAS visibles (adaptables), repartidas en las últimas ~3 semanas;
//   - tiempos por decisión entre 40 y 120 s (más la lectura que ya no cuenta): nunca 0 s;
//   - hay respuestas «No sé», distintos niveles de seguridad y calificaciones de 1 a 5 en varias misiones;
//   - fuerte en Formulación diagnóstica, débil en Manejo terapéutico;
//   - repite un error probable (≥ 2 veces) y por eso su siguiente misión es un REFUERZO (regla 1);
//   - el perfil «Alumno nuevo» existe y está vacío;
//   - las fechas de las decisiones del motor y de las calificaciones también son de la historia (no «ahora»).
func TestSembrarBruno_HistoriaCreible(t *testing.T) {
	base, resumen := sembrarEnBaseNueva(t, semillaDeLaDemo)
	t.Log("\n" + resumen.Markdown())

	if n := len(resumen.Misiones); n < 12 || n > 15 {
		t.Errorf("Bruno completó %d misiones; se pedían entre 12 y 15", n)
	}

	// Todas visibles: ninguna de las 7 sin casilla adaptable.
	var ocultasJugadas int
	base.Valor(t, []any{&ocultasJugadas}, `
		SELECT count(DISTINCT m.codigo) FROM sesion s JOIN mision m ON m.id = s.mision_id JOIN estudiante e ON e.id = s.estudiante_id
		 WHERE e.correo = 'bruno@demo.oddysmedic.test'
		   AND NOT EXISTS (SELECT 1 FROM posicion_variante pv JOIN posicion p ON p.id = pv.posicion_id
		                    WHERE p.mision_id = m.id GROUP BY pv.posicion_id HAVING count(*) >= 2)`)
	if ocultasJugadas != 0 {
		t.Errorf("Bruno jugó %d misiones que no son adaptables", ocultasJugadas)
	}

	// Fechas: dentro de las últimas ~3 semanas, la última «ayer» o antes, en orden, y de día.
	primera, ultima := resumen.Misiones[0].Inicio, resumen.Misiones[len(resumen.Misiones)-1].Fin
	if dias := hoyDePrueba.Sub(primera).Hours() / 24; dias < 14 || dias > 22 {
		t.Errorf("la primera misión es de hace %.1f días; se esperaban entre 14 y 22", dias)
	}
	if ultima.After(hoyDePrueba) {
		t.Errorf("la última misión termina %v, en el futuro respecto de hoy (%v)", ultima, hoyDePrueba)
	}
	for i := 1; i < len(resumen.Misiones); i++ {
		if !resumen.Misiones[i].Inicio.After(resumen.Misiones[i-1].Fin) {
			t.Errorf("la misión %d empieza antes de que termine la anterior", i+1)
		}
	}
	for i, m := range resumen.Misiones {
		if h := m.Inicio.Hour(); h < 9 || h > 22 {
			t.Errorf("la misión %d empieza a las %d h; se esperaba entre las 9 y las 22", i+1, h)
		}
	}

	// Tiempos por decisión: de 40 a 120 s (el tiempo que pasa entre mostrar la parada y responder).
	var minimo, maximo, fueraDeRango int
	base.Valor(t, []any{&minimo, &maximo, &fueraDeRango}, `
		SELECT min(extract(epoch FROM (i.respondido_en - i.mostrado_en)))::int,
		       max(extract(epoch FROM (i.respondido_en - i.mostrado_en)))::int,
		       count(*) FILTER (WHERE extract(epoch FROM (i.respondido_en - i.mostrado_en)) NOT BETWEEN 40 AND 120)::int
		  FROM intento i JOIN sesion s ON s.id = i.sesion_id JOIN estudiante e ON e.id = s.estudiante_id
		 WHERE e.correo = 'bruno@demo.oddysmedic.test'`)
	if minimo < 40 || maximo > 120 || fueraDeRango != 0 {
		t.Errorf("tiempo por decisión: mínimo %d s, máximo %d s, %d fuera de 40–120 s", minimo, maximo, fueraDeRango)
	}

	// «No sé», niveles de seguridad y calificaciones.
	var noSe, poco, algo, mucho, calificadas, estrellasDistintas int
	base.Valor(t, []any{&noSe, &poco, &algo, &mucho}, `
		SELECT count(*) FILTER (WHERE i.tipo_respuesta = 'No sé'), count(*) FILTER (WHERE i.confianza = 'Poco'),
		       count(*) FILTER (WHERE i.confianza = 'Algo'), count(*) FILTER (WHERE i.confianza = 'Mucho')
		  FROM intento i JOIN sesion s ON s.id = i.sesion_id JOIN estudiante e ON e.id = s.estudiante_id
		 WHERE e.correo = 'bruno@demo.oddysmedic.test'`)
	base.Valor(t, []any{&calificadas, &estrellasDistintas}, `
		SELECT count(*), count(DISTINCT f.calificacion) FROM feedback_sesion f JOIN sesion s ON s.id = f.sesion_id
		  JOIN estudiante e ON e.id = s.estudiante_id WHERE e.correo = 'bruno@demo.oddysmedic.test'`)
	if noSe < 1 || poco < 1 || algo < 1 || mucho < 1 {
		t.Errorf("faltan variedad: No sé=%d, Poco=%d, Algo=%d, Mucho=%d", noSe, poco, algo, mucho)
	}
	if calificadas < 4 || estrellasDistintas < 2 {
		t.Errorf("calificaciones: %d misiones calificadas con %d valores distintos; se esperaban varias y variadas", calificadas, estrellasDistintas)
	}

	// Las fechas de las decisiones y de las calificaciones son de la historia.
	var posteriores int
	base.Valor(t, []any{&posteriores}, `
		SELECT (SELECT count(*) FROM decision_adaptativa WHERE fecha > $1) + (SELECT count(*) FROM feedback_sesion WHERE creado_en > $1)
		     + (SELECT count(*) FROM estado_competencia WHERE actualizado_en > $1)`, hoyDePrueba)
	if posteriores != 0 {
		t.Errorf("%d filas (decisiones, calificaciones o niveles) tienen fecha posterior a hoy: usaron la hora real", posteriores)
	}

	// Perfil por competencia.
	por := map[string]sembrador.CompetenciaFinal{}
	for _, c := range resumen.Competencias {
		por[c.Nombre] = c
	}
	fuerte, debil := por["Formulación diagnóstica"], por["Manejo terapéutico"]
	if fuerte.Total < 3 || debil.Total < 3 {
		t.Fatalf("pocas respuestas por competencia: %+v / %+v", fuerte, debil)
	}
	// Solo hay 3 paradas de Formulación diagnóstica en misiones visibles: 3/3 es lo que da un nivel ~70 %.
	if p := float64(fuerte.Aciertos) / float64(fuerte.Total); p < 0.6 {
		t.Errorf("Formulación diagnóstica: %.0f %% de aciertos; debía ser su fortaleza (≥ 60 %%)", p*100)
	}
	if fuerte.Nivel < 60 || fuerte.Nivel > 80 {
		t.Errorf("nivel de Formulación diagnóstica: %d %%; se esperaba ~70 %%", fuerte.Nivel)
	}
	if debil.Nivel > 35 {
		t.Errorf("nivel de Manejo terapéutico: %d %%; debía ser su debilidad (≤ 35 %%)", debil.Nivel)
	}
	if p := float64(debil.Aciertos) / float64(debil.Total); p < 0.2 || p > 0.5 {
		t.Errorf("Manejo terapéutico: %.0f %% de aciertos; se esperaba ~35 %%", p*100)
	}
	if fuerte.Theta <= debil.Theta {
		t.Errorf("θ de Formulación diagnóstica (%.2f) debía superar al de Manejo terapéutico (%.2f)", fuerte.Theta, debil.Theta)
	}

	// Error repetido y refuerzo.
	if resumen.ErrorVeces < 2 {
		t.Errorf("el error %s se repitió %d veces; se pedían al menos 2", resumen.ErrorCodigo, resumen.ErrorVeces)
	}
	if resumen.Siguiente.Regla != "error_repetido" {
		t.Errorf("la siguiente misión sale por la regla %q; se esperaba error_repetido", resumen.Siguiente.Regla)
	}
	var completada bool
	base.Valor(t, []any{&completada}, `
		SELECT EXISTS (SELECT 1 FROM sesion s JOIN mision m ON m.id = s.mision_id JOIN estudiante e ON e.id = s.estudiante_id
		                WHERE e.correo = 'bruno@demo.oddysmedic.test' AND s.estado = 'Finalizada' AND m.id::text = $1)`, resumen.Siguiente.Mision.ID)
	if completada {
		t.Error("la misión de refuerzo recomendada ya la había completado")
	}

	// El alumno nuevo existe y está vacío; Bruno tiene nombre y correo.
	var progresoDelNuevo int
	base.Valor(t, []any{&progresoDelNuevo}, `
		SELECT (SELECT count(*) FROM sesion s JOIN estudiante e ON e.id = s.estudiante_id WHERE e.correo = 'nuevo@demo.oddysmedic.test')
		     + (SELECT count(*) FROM estudiante WHERE correo = 'nuevo@demo.oddysmedic.test') - 1`)
	if progresoDelNuevo != 0 {
		t.Errorf("el perfil nuevo debía existir (1 fila) y no tener sesiones; diferencia: %d", progresoDelNuevo)
	}
	var nombre string
	base.Valor(t, []any{&nombre}, `SELECT nombre FROM estudiante WHERE correo = 'bruno@demo.oddysmedic.test'`)
	if nombre != "Bruno" {
		t.Errorf("el nombre de Bruno es %q", nombre)
	}
}

// TestSembrarBruno_EsDeterminista: con la misma semilla y la misma fecha, dos siembras en bases
// distintas dan EXACTAMENTE el mismo Bruno (mismas misiones, respuestas, tiempos, fechas y θ).
// Con otra semilla, el Bruno es distinto.
func TestSembrarBruno_EsDeterminista(t *testing.T) {
	_, a := sembrarEnBaseNueva(t, semillaDeLaDemo)
	_, b := sembrarEnBaseNueva(t, semillaDeLaDemo)
	if huellaDe(a) != huellaDe(b) {
		t.Errorf("la misma semilla dio dos Brunos distintos:\n%s\n---\n%s", huellaDe(a), huellaDe(b))
	}
	_, c := sembrarEnBaseNueva(t, 7)
	if huellaDe(a) == huellaDe(c) {
		t.Error("dos semillas distintas dieron el mismo Bruno")
	}
}

// TestSembrarBruno_NoSeSiembraDosVeces: si Bruno ya tiene progreso, sembrar de nuevo falla con un
// mensaje que dice cómo reiniciarlo (y no duplica nada).
func TestSembrarBruno_NoSeSiembraDosVeces(t *testing.T) {
	base, _ := sembrarEnBaseNueva(t, semillaDeLaDemo)
	deps := sembrador.Construir(base.BD, repository.PoliticaDeVisibilidad{SoloAdaptables: true}, diagnosticoDeLaDemo, sembrador.NuevoRelojSimulado(hoyDePrueba))
	if _, err := sembrador.SembrarBruno(context.Background(), deps, sembrador.OpcionesPorDefecto(semillaDeLaDemo, hoyDePrueba)); err == nil {
		t.Fatal("sembrar a Bruno por segunda vez debía fallar")
	}
}

// huellaDe resume un Bruno en un texto comparable: todo lo que sale de la simulación.
func huellaDe(r sembrador.Resumen) string {
	texto := fmt.Sprintf("error=%s×%d siguiente=%s(%s) medio=%d\n", r.ErrorCodigo, r.ErrorVeces, r.Siguiente.Mision.Codigo, r.Siguiente.Regla, r.SegundosMedio)
	for _, m := range r.Misiones {
		texto += fmt.Sprintf("%s %s %d/%d noSe=%d est=%d %q\n", m.Codigo, m.Inicio.Format(time.RFC3339), m.Aciertos, m.Total, m.NoSe, m.Calificacion, m.Comentario)
	}
	for _, c := range r.Competencias {
		texto += fmt.Sprintf("%s %d/%d θ=%.9f\n", c.Codigo, c.Aciertos, c.Total, c.Theta)
	}
	return texto
}
