package sembrador

import (
	"fmt"
	"strings"
)

// Markdown escribe el perfil final de Bruno como un informe legible (lo usa el reporte de la Tarea 2).
//
// Devuelve el texto en Markdown.
func (r Resumen) Markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "### Perfil de Bruno (semilla %d)\n\n", r.Semilla)

	aciertos, total := 0, 0
	for _, m := range r.Misiones {
		aciertos += m.Aciertos
		total += m.Total
	}
	fmt.Fprintf(&b, "%d misiones completadas · %d de %d decisiones acertadas (%d %%) · tiempo medio por decisión %d s\n\n",
		len(r.Misiones), aciertos, total, porcentaje(aciertos, total), r.SegundosMedio)

	b.WriteString("| # | Fecha | Misión | Paciente | Aciertos | Refuerzo | «No sé» | Estrellas |\n| --- | --- | --- | --- | --- | --- | --- | --- |\n")
	for i, m := range r.Misiones {
		estrellas := "—"
		if m.Calificacion > 0 {
			estrellas = fmt.Sprint(m.Calificacion)
		}
		fmt.Fprintf(&b, "| %d | %s | %s (%s) | %s | %d/%d | %d | %d | %s |\n", i+1, m.Inicio.Format("02/01 15:04"), m.Titulo, m.Codigo, m.Paciente, m.Aciertos, m.Total, m.Refuerzo, m.NoSe, estrellas)
	}

	b.WriteString("\n| Competencia | Aciertos | θ | Nivel | Estado |\n| --- | --- | --- | --- | --- |\n")
	for _, c := range r.Competencias {
		fmt.Fprintf(&b, "| %s | %d/%d (%d %%) | %.2f | %d %% | %s |\n", c.Nombre, c.Aciertos, c.Total, porcentaje(c.Aciertos, c.Total), c.Theta, c.Nivel, c.Estado)
	}

	fmt.Fprintf(&b, "\nError probable repetido: **%s** (%s), %d veces.\n", r.ErrorTitulo, r.ErrorCodigo, r.ErrorVeces)
	fmt.Fprintf(&b, "\nSiguiente misión: **%s** (%s), regla `%s`, P de acierto estimada %d %%.\n> %s\n",
		r.Siguiente.Mision.TituloPublico, r.Siguiente.Mision.Codigo, r.Siguiente.Regla, r.Siguiente.Probabilidad, r.Siguiente.Motivo)
	return b.String()
}

// porcentaje calcula parte/total en porcentaje entero (0 si total es 0).
func porcentaje(parte, total int) int {
	if total == 0 {
		return 0
	}
	return int(float64(parte)/float64(total)*100 + 0.5)
}
