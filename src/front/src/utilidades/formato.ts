// Utilidades de formato compartidas por todas las pantallas.
//
// Responsabilidad: una sola forma de escribir tiempos, fechas, porcentajes y nombres. Así
// /inicio, /resultado y /progreso siempre dicen lo mismo de lo mismo.

const MS_POR_DIA = 24 * 60 * 60 * 1000;
const DIAS_PARA_FECHA = 28;

/** «45 s», «2 min», «5 min 02 s». Redondea antes de repartir: los segundos nunca llegan a 60. */
export function formatDuration(totalSeconds: number) {
  const total = Math.max(0, Math.round(totalSeconds));
  const minutes = Math.floor(total / 60);
  const seconds = total % 60;
  if (minutes === 0) return `${seconds} s`;
  if (seconds === 0) return `${minutes} min`;
  return `${minutes} min ${String(seconds).padStart(2, "0")} s`;
}

const fechaCorta = new Intl.DateTimeFormat("es", { day: "numeric", month: "short" });

/** «5 nov». */
export function formatShortDate(at: number) {
  return fechaCorta.format(at).replace(".", "");
}

const fechaYHora = new Intl.DateTimeFormat("es", {
  day: "numeric",
  month: "short",
  hour: "2-digit",
  minute: "2-digit",
  hour12: false,
});

/** «18 dic, 21:36». */
export function formatFechaYHora(at: number) {
  return fechaYHora.format(at).replace(/\./g, "");
}

/** «hoy», «ayer», «hace 2 días»; pasadas cuatro semanas, la fecha. */
export function formatRelativeDay(at: number, now = Date.now()) {
  const inicioDe = (tiempo: number) => new Date(tiempo).setHours(0, 0, 0, 0);
  const dias = Math.round((inicioDe(now) - inicioDe(at)) / MS_POR_DIA);
  if (dias <= 0) return "hoy";
  if (dias === 1) return "ayer";
  if (dias < DIAS_PARA_FECHA) return `hace ${dias} días`;
  return formatShortDate(at);
}

/** «1 respuesta», «3 respuestas». */
export function plural(cantidad: number, uno: string, varios: string) {
  return `${cantidad} ${cantidad === 1 ? uno : varios}`;
}

/**
 * El nombre del paciente sin las marcas editoriales del banco: «Elena (ficticia)» → «Elena».
 * Los pacientes son ficticios y la interfaz ya lo dice en otro sitio.
 */
export function nombreDePaciente(alias: string) {
  return (
    alias.replace(/\s*\((ficticia|ficticio|sintética|sintético)\)\s*$/i, "").trim() || "Paciente"
  );
}

const unidadesEnSingular: Record<string, string> = { años: "año", meses: "mes", días: "día" };

/**
 * «68 años», «1 año», «3 meses», «10 días». Vacío si la edad no está definida.
 * La unidad viene del banco («Años», «Meses», «Días») y se escribe en minúscula; con una sola
 * unidad va en singular.
 */
export function edadDePaciente(edad?: number, unidad?: string) {
  if (edad === undefined || edad === null) return "";
  const unidadEnMinuscula = (unidad ?? "").toLowerCase();
  const nombreDeLaUnidad =
    edad === 1 ? (unidadesEnSingular[unidadEnMinuscula] ?? unidadEnMinuscula) : unidadEnMinuscula;
  return `${edad.toLocaleString("es")} ${nombreDeLaUnidad}`.trim();
}

/**
 * «Elena, 68 años». Si la edad no está definida, solo el nombre («Hugo»). Es el texto con que
 * TODAS las tarjetas nombran al paciente.
 */
export function pacienteConEdad(paciente: { alias: string; edad?: number; unidad_edad?: string }) {
  const nombre = nombreDePaciente(paciente.alias);
  const edad = edadDePaciente(paciente.edad, paciente.unidad_edad);
  return edad ? `${nombre}, ${edad}` : nombre;
}

/** θ con signo tipográfico: «−0.70». */
export function formatTheta(theta: number) {
  return theta.toFixed(2).replace("-", "−");
}
