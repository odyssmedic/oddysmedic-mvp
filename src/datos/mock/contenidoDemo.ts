// Contenido de la demostración sin backend.
//
// Responsabilidad: el caso de Elena (tres paradas, dos variantes en la primera), el catálogo de
// mundos, territorios y misiones de ejemplo, y los textos con los que la demo se presenta.
// Es el mismo contenido que tenía App.tsx antes de la reorganización, ahora en un solo lugar y
// con la forma de la API.
//
// Solo lo usa MockDataSource. Con backend, este archivo no se carga en ninguna pantalla.
import type { CompetencyId } from "./motorDemo";
import { worstCaseLongName, worstCasePatient, worstCaseStop } from "./peorCaso";
import { usarPeorCaso } from "../desarrollo";

export const ID_ELENA = "mis-elena";
export const ID_TERRITORIO = "TER-ENDO";
export const ID_MUNDO = "MUN-MI";

/** Tiempo estimado por decisión: «unos 6 minutos» para las tres paradas de Elena. */
export const SEGUNDOS_POR_PARADA = 120;

export type OpcionDemo = {
  id: string;
  texto: string;
  explicacion: string;
  correcta?: boolean;
  error?: string;
};

export type ParadaDemo = {
  orden: number;
  titulo: string;
  competencia: CompetencyId;
  /** d de la parada (la 1 depende de la variante). */
  dificultad: number;
  enunciado: string;
  opciones: OpcionDemo[];
  recordatorio: string;
};

const errorEstadio = "Confunde estado subclínico y manifiesto";
const errorOrigen = "Confunde origen primario y central";
const errorHormona = "Confunde sustitución y bloqueo hormonal";
const errorSeguimiento = "Confunde etiología y seguimiento";

const paradasBase: ParadaDemo[] = [
  {
    orden: 1,
    titulo: "Diagnóstico",
    competencia: "interpretacion",
    dificultad: 0,
    enunciado: "¿Qué diagnóstico explica mejor el perfil tiroideo presentado?",
    opciones: [
      {
        id: "p1-a",
        texto: "Hipotiroidismo primario manifiesto",
        explicacion: "Integra TSH alta y T4 libre baja.",
        correcta: true,
      },
      {
        id: "p1-b",
        texto: "Hipotiroidismo subclínico",
        explicacion: "No concuerda con T4 libre baja.",
        error: errorEstadio,
      },
      {
        id: "p1-c",
        texto: "Hipotiroidismo central",
        explicacion: "TSH marcadamente alta favorece falla primaria.",
        error: errorOrigen,
      },
      {
        id: "p1-d",
        texto: "Hipertiroidismo primario",
        explicacion: "El patrón hormonal es opuesto.",
        error: errorEstadio,
      },
    ],
    recordatorio: "Relaciona ambas pruebas: no interpretes solo la TSH.",
  },
  {
    orden: 2,
    titulo: "Tratamiento",
    competencia: "manejo",
    dificultad: -1,
    enunciado: "Confirmado el diagnóstico, ¿qué fármaco es el tratamiento de primera línea?",
    opciones: [
      {
        id: "p2-a",
        texto: "Levotiroxina",
        explicacion: "Sustituye la hormona tiroidea.",
        correcta: true,
      },
      {
        id: "p2-b",
        texto: "Metimazol",
        explicacion: "Inhibe la producción hormonal; no corresponde a este déficit.",
        error: errorHormona,
      },
      {
        id: "p2-c",
        texto: "Propranolol como único tratamiento",
        explicacion: "No repone la hormona que falta.",
        error: errorHormona,
      },
      {
        id: "p2-d",
        texto: "Liotironina de rutina como primera elección",
        explicacion: "No es la opción rutinaria de primera línea.",
        error: errorHormona,
      },
    ],
    recordatorio: "Distingue sustituir la hormona de bloquear su síntesis.",
  },
  {
    orden: 3,
    titulo: "Seguimiento",
    competencia: "seleccion",
    dificultad: 0,
    enunciado: "¿Qué prueba debe guiar el seguimiento rutinario de este hipotiroidismo tratado?",
    opciones: [
      {
        id: "p3-a",
        texto: "TSH sérica",
        explicacion: "Es la prueba principal de seguimiento.",
        correcta: true,
      },
      {
        id: "p3-b",
        texto: "Anticuerpos antiperoxidasa seriados",
        explicacion: "No ajustan el reemplazo.",
        error: errorSeguimiento,
      },
      {
        id: "p3-c",
        texto: "Ecografía tiroidea seriada",
        explicacion: "No mide la respuesta bioquímica.",
        error: errorSeguimiento,
      },
      {
        id: "p3-d",
        texto: "T3 total como única prueba",
        explicacion: "No es la prueba principal de control.",
        error: errorSeguimiento,
      },
    ],
    recordatorio: "No confundas la prueba de seguimiento con el estudio de la causa.",
  },
];

/** Las paradas de Elena. Con ?data=worst, la primera trae textos extremos. */
export function paradasDeElena(): ParadaDemo[] {
  if (!usarPeorCaso()) return paradasBase;
  const extrema = worstCaseStop.options.map((opcion, indice) => ({
    id: `p1-${"abcd"[indice]}`,
    texto: opcion.text,
    explicacion: opcion.explanation,
    correcta: opcion.correct,
    error: opcion.correct ? undefined : errorEstadio,
  }));
  return [
    { ...paradasBase[0], enunciado: worstCaseStop.question, opciones: extrema },
    ...paradasBase.slice(1),
  ];
}

/** Variantes autorizadas de la parada 1: misma pregunta, distinta información en el panel. */
export type VarianteDemo = "estandar" | "guiada";

export const variantesDeElena: Array<{ id: VarianteDemo; nombre: string; dificultad: number }> = [
  { id: "estandar", nombre: "Estándar", dificultad: 0 },
  { id: "guiada", nombre: "Guiada", dificultad: -1.5 },
];

export function pacienteDeElena() {
  if (usarPeorCaso()) {
    return {
      nombre: worstCasePatient.name,
      titulo: worstCasePatient.caseTitle,
      motivo: worstCasePatient.complaint,
      edad: 101,
    };
  }
  return {
    nombre: "Elena",
    titulo: "Consulta por cansancio",
    motivo: "Cansancio persistente",
    edad: 68,
  };
}

type FilaDeDato = {
  grupo: "Historia" | "Exploración" | "Laboratorio" | "Estudios" | "Evolución";
  etiqueta: string;
  valor: string;
  referencia?: string;
  tipo: "Campo caso" | "Evento";
};

/**
 * Lo que la variante muestra de Elena en cada parada.
 *
 * La guiada agrega la historia actual, la exploración y un laboratorio más. A partir de la
 * parada 2 aparece el diagnóstico, y en la 3 el tratamiento y el plan: lo que ya pasó en la
 * historia.
 */
export function datosDeElena(variante: VarianteDemo, orden: number): FilaDeDato[] {
  const guiada = variante === "guiada";
  const paciente = pacienteDeElena();
  const historia: FilaDeDato[] = [
    {
      grupo: "Historia" as const,
      tipo: "Campo caso",
      etiqueta: "Edad",
      valor: `${paciente.edad} años`,
    },
    { grupo: "Historia" as const, tipo: "Campo caso", etiqueta: "Sexo", valor: "Femenino" },
    {
      grupo: "Historia" as const,
      tipo: "Campo caso",
      etiqueta: "Motivo de consulta",
      valor: paciente.motivo,
    },
    ...(guiada
      ? [
          {
            grupo: "Historia" as const,
            tipo: "Campo caso" as const,
            etiqueta: "Historia actual",
            valor:
              "Tres meses de cansancio progresivo, intolerancia al frío y estreñimiento. Sin alteración de conciencia ni deterioro agudo.",
          },
        ]
      : []),
    {
      grupo: "Historia" as const,
      tipo: "Campo caso",
      etiqueta: "Antecedentes",
      valor:
        "Sin enfermedad tiroidea conocida, cardiopatía, cirugía tiroidea ni uso de amiodarona o litio. No toma biotina.",
    },
    {
      grupo: "Historia" as const,
      tipo: "Campo caso",
      etiqueta: "Alergias",
      valor: "Niega alergias medicamentosas conocidas.",
    },
    {
      grupo: "Historia" as const,
      tipo: "Campo caso",
      etiqueta: "Contexto",
      valor: "Consulta ambulatoria",
    },
  ];
  const exploracion: FilaDeDato[] = guiada
    ? [
        {
          grupo: "Exploración" as const,
          tipo: "Evento",
          etiqueta: "Signos vitales",
          valor: "FC 58 lat/min, PA 124/76 mmHg, T 36.2 °C.",
        },
        {
          grupo: "Exploración" as const,
          tipo: "Evento",
          etiqueta: "Exploración",
          valor: "Piel seca, orientada, sin edema.",
        },
      ]
    : [];
  // Valor, unidad y referencia del banco (EVENTOS_CLINICOS). Nunca «alto» ni «bajo».
  const laboratorio: FilaDeDato[] = [
    {
      grupo: "Laboratorio" as const,
      tipo: "Evento",
      etiqueta: "TSH",
      valor: "24 mUI/L",
      referencia: "0.4–4 mUI/L",
    },
    {
      grupo: "Laboratorio" as const,
      tipo: "Evento",
      etiqueta: "T4 libre",
      valor: "0.5 ng/dL",
      referencia: "0.8–1.8 ng/dL",
    },
    ...(guiada
      ? [
          {
            grupo: "Laboratorio" as const,
            tipo: "Evento" as const,
            etiqueta: "Hemoglobina",
            valor: "13 g/dL",
            referencia: "12–16 g/dL",
          },
        ]
      : []),
  ];
  const evolucion: FilaDeDato[] = [
    ...(orden > 1
      ? [
          {
            grupo: "Evolución" as const,
            tipo: "Evento" as const,
            etiqueta: "Diagnóstico",
            valor: "Hipotiroidismo primario manifiesto",
          },
        ]
      : []),
    ...(orden > 2
      ? [
          {
            grupo: "Evolución" as const,
            tipo: "Evento" as const,
            etiqueta: "Tratamiento",
            valor: "Levotiroxina 25 µg",
          },
          {
            grupo: "Evolución" as const,
            tipo: "Evento" as const,
            etiqueta: "Plan",
            valor: "TSH en 3 meses",
          },
        ]
      : []),
  ];
  return [...historia, ...exploracion, ...laboratorio, ...evolucion];
}

/** Una misión del catálogo de la demo. Solo la de Elena se puede jugar. */
export type MisionDemo = {
  id: string;
  codigo: string;
  titulo: string;
  paciente: string;
  edad: number;
  sexo: "Femenino" | "Masculino";
  /** Nombre del caso en el historial de ejemplo (Lucía y Marta ya están jugadas). */
  casoDeEjemplo?: string;
  nivel: number;
};

export function catalogoDeMisiones(): MisionDemo[] {
  const paciente = pacienteDeElena();
  return [
    {
      id: ID_ELENA,
      codigo: "MIS-ELENA",
      titulo: paciente.titulo,
      paciente: paciente.nombre,
      edad: paciente.edad,
      sexo: "Femenino",
      nivel: 1,
    },
    {
      id: "mis-rafael",
      codigo: "MIS-RAFAEL",
      titulo: "Una consulta preventiva y su seguimiento",
      paciente: "Rafael",
      edad: 52,
      sexo: "Masculino",
      nivel: 1,
    },
    {
      id: "mis-lucia",
      codigo: "MIS-LUCIA",
      titulo: "Malestar tras una gastroenteritis",
      paciente: usarPeorCaso() ? worstCaseLongName : "Lucía",
      edad: 24,
      sexo: "Femenino",
      casoDeEjemplo: "Lucía",
      nivel: 1,
    },
    {
      id: "mis-marta",
      codigo: "MIS-MARTA",
      titulo: "Palpitaciones y pérdida de peso",
      paciente: "Marta",
      edad: 35,
      sexo: "Femenino",
      casoDeEjemplo: "Marta",
      nivel: 1,
    },
    {
      id: "mis-elena-2",
      codigo: "MIS-ELENA-2",
      titulo: "Continuidad del cuidado",
      paciente: "Elena",
      edad: 68,
      sexo: "Femenino",
      nivel: 2,
    },
    {
      id: "mis-sofia",
      codigo: "MIS-SOFIA",
      titulo: "Consulta por mareos",
      paciente: "Sofía",
      edad: 41,
      sexo: "Femenino",
      nivel: 2,
    },
  ];
}

/** Casos que el motor de la demo puede recomendar al terminar Elena (cada uno, una competencia). */
export const candidatosSiguientes: Array<{
  misionId: string;
  competencyId: CompetencyId;
  difficulty: number;
  reason: string;
}> = [
  {
    misionId: "mis-rafael",
    competencyId: "interpretacion",
    difficulty: -1,
    reason:
      "interpretación de resultados es donde más te conviene practicar, y esta misión vuelve a pedirte interpretar pruebas",
  },
  {
    misionId: "mis-elena-2",
    competencyId: "seleccion",
    difficulty: -0.5,
    reason:
      "aún no tenemos suficiente evidencia de cómo eliges pruebas de control, y esta misión te lo pide",
  },
];

export const MUNDOS_DEMO = [
  { codigo: ID_MUNDO, nombre: "Medicina Interna", disponible: true },
  { codigo: "MUN-PED", nombre: "Pediatría", disponible: false },
  { codigo: "MUN-GO", nombre: "Ginecología y Obstetricia", disponible: false },
  { codigo: "MUN-EM", nombre: "Emergencias", disponible: false },
];

export const TERRITORIOS_DEMO = [
  { codigo: ID_TERRITORIO, nombre: "Endocrinología", icono: "tiroides", disponible: true },
  { codigo: "TER-CARD", nombre: "Cardiología", icono: "corazon", disponible: false },
  { codigo: "TER-INFE", nombre: "Infectología", icono: "microbio", disponible: false },
  { codigo: "TER-NEFR", nombre: "Nefrología", icono: "rinon", disponible: false },
];

/** Alumnos de «Probar como». El segundo empieza con menos nivel en interpretación. */
export const ALUMNOS_DEMO: Array<{
  id: "bruno" | "menos-experiencia";
  nombre: string;
  thetaInterpretacion?: number;
}> = [
  { id: "bruno", nombre: "Bruno (nivel actual)" },
  { id: "menos-experiencia", nombre: "Alumno con menos experiencia", thetaInterpretacion: -0.6 },
];
