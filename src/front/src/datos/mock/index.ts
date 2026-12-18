// Capa de datos: MockDataSource, la implementación sin backend.
//
// Responsabilidad: que la demo de Vercel funcione igual que antes, sin servidor, devolviendo
// EXACTAMENTE la misma forma que la API. Aquí sí vive un motor en el navegador (motorDemo.ts,
// el de siempre): con backend, ese motor no se usa (docs/DECISIONES.md, D-06).
//
// El estado de la demo vive en sessionStorage, como antes: no pasa de una pestaña a otra.
// Las cifras se recalculan en cada consulta repitiendo las respuestas guardadas sobre el nivel
// de partida, así reabrir una pantalla nunca cuenta dos veces una respuesta.
import { ErrorDeApi } from "../../api/cliente";
import type {
  AlumnoDeDemo,
  Competencia,
  Correccion,
  Dato,
  EnviarIntento,
  FeedbackDeSesion,
  FuenteDeDatos,
  Intento,
  Mision,
  MisionDetalle,
  Paciente,
  Parada,
  Progreso,
  Resultado,
  Sesion,
  SiguienteCaso,
} from "../fuente";
import {
  ALUMNOS_DEMO,
  candidatosSiguientes,
  catalogoDeMisiones,
  datosDeElena,
  ID_ELENA,
  ID_MUNDO,
  ID_TERRITORIO,
  MUNDOS_DEMO,
  pacienteDeElena,
  paradasDeElena,
  SEGUNDOS_POR_PARADA,
  TERRITORIOS_DEMO,
  variantesDeElena,
  type MisionDemo,
  type ParadaDemo,
  type VarianteDemo,
} from "./contenidoDemo";
import { datosDeDesarrollo, usarPeorCaso } from "../desarrollo";
import { seededDecisions, seededSystemDecisions, type Decision } from "./historialDemo";
import {
  applyAnswer,
  closestToTarget,
  describeCompetency,
  probability,
  recommendCase,
  seedCompetencies,
  sigma,
  type CompetencyState,
} from "./motorDemo";
import { manySystemDecisions, progressFixture, worstCompetencyName } from "./peorCaso";

const CLAVE_ESTADO = "oddys-demo";
const PORCENTAJE = 100;
const META_PORCENTAJE = 75;
const FEEDBACK_TRAS_CONFIRMAR = "Tras confirmar";
const NO_SE = "No sé";

type IdAlumno = (typeof ALUMNOS_DEMO)[number]["id"];

type RespuestaDemo = {
  orden: number;
  tipo: "Opción" | "No sé" | "Omisión";
  opcionId?: string;
  confianza: string;
  mostradaEn: number;
  respondidaEn: number;
};

type SesionDemo = {
  id: string;
  alumno: IdAlumno;
  variante: VarianteDemo;
  inicio: number;
  fin?: number;
  mostradas: Record<number, number>;
  respuestas: RespuestaDemo[];
  feedback?: FeedbackDeSesion;
};

type EstadoDemo = { alumno: IdAlumno; sesiones: SesionDemo[] };

/** Lee el estado guardado; si no hay (o está corrupto), empieza de cero. */
function leerEstado(): EstadoDemo {
  try {
    const guardado = JSON.parse(
      sessionStorage.getItem(CLAVE_ESTADO) ?? "null",
    ) as EstadoDemo | null;
    if (guardado && Array.isArray(guardado.sesiones)) return guardado;
  } catch {
    // estado ilegible: se descarta
  }
  return { alumno: "bruno", sesiones: [] };
}

function guardarEstado(estado: EstadoDemo) {
  try {
    sessionStorage.setItem(CLAVE_ESTADO, JSON.stringify(estado));
  } catch {
    // Sin almacenamiento la demo funciona igual, pero no recuerda nada al recargar.
  }
}

/** Simula la espera de red: así los estados de carga también se ven en la demo. */
function enUnMomento<T>(valor: () => T): Promise<T> {
  return new Promise((resolver, rechazar) => {
    setTimeout(() => {
      try {
        resolver(valor());
      } catch (error) {
        rechazar(error);
      }
    }, 0);
  });
}

function noEncontrado(): never {
  throw new ErrorDeApi(404, "no_encontrado", "No encontramos lo que buscas.");
}

function conflicto(mensaje: string): never {
  throw new ErrorDeApi(409, "conflicto", mensaje);
}

/**
 * El perfil (nombre, sexo y edad) del paciente de un caso del historial de ejemplo, tal como lo
 * entregaría el API en `perfil_paciente`. Sale del catálogo de misiones de la demo.
 */
function perfilDelCaso(nombreDelCaso: string): Paciente {
  const mision = catalogoDeMisiones().find(
    ({ paciente, casoDeEjemplo }) => (casoDeEjemplo ?? paciente) === nombreDelCaso,
  );
  return mision
    ? { alias: nombreDelCaso, edad: mision.edad, unidad_edad: "Años", sexo: mision.sexo }
    : { alias: nombreDelCaso };
}

export class MockDataSource implements FuenteDeDatos {
  readonly tipo = "demo" as const;

  readonly demo = {
    alumnos: ALUMNOS_DEMO.map(({ id, nombre }): AlumnoDeDemo => ({ id, nombre })),
    alumnoActual: () => leerEstado().alumno,
    elegirAlumno: (id: string) => {
      const estado = leerEstado();
      if (ALUMNOS_DEMO.some((alumno) => alumno.id === id)) {
        estado.alumno = id as IdAlumno;
        guardarEstado(estado);
      }
    },
    reiniciar: () => {
      try {
        sessionStorage.removeItem(CLAVE_ESTADO);
      } catch {
        // nada que borrar
      }
    },
  };

  // --- Navegación ----------------------------------------------------------------------------

  mundos() {
    return enUnMomento(() => ({
      mundos: MUNDOS_DEMO.map((mundo) => ({
        codigo: mundo.codigo,
        nombre: mundo.nombre,
        estado: mundo.disponible ? ("Disponible" as const) : ("Próximamente" as const),
        territorios: mundo.codigo === ID_MUNDO ? TERRITORIOS_DEMO.length : 0,
        misiones: mundo.codigo === ID_MUNDO ? catalogoDeMisiones().length : 0,
      })),
    }));
  }

  territorios(mundo: string) {
    return enUnMomento(() => {
      const encontrado = MUNDOS_DEMO.find(({ codigo }) => codigo === mundo) ?? noEncontrado();
      return {
        mundo: { codigo: encontrado.codigo, nombre: encontrado.nombre },
        territorios:
          mundo === ID_MUNDO
            ? TERRITORIOS_DEMO.map((territorio) => ({
                codigo: territorio.codigo,
                nombre: territorio.nombre,
                estado: territorio.disponible ? ("Disponible" as const) : ("Próximamente" as const),
                icono: territorio.icono,
                misiones: territorio.disponible ? catalogoDeMisiones().length : 0,
              }))
            : [],
      };
    });
  }

  misiones(territorio: string) {
    return enUnMomento(() => {
      if (territorio !== ID_TERRITORIO) noEncontrado();
      const estado = leerEstado();
      const recomendada = this.recomendar(estado);
      const orden = { Recomendada: 0, Disponible: 1, Completada: 2 };
      const misiones = catalogoDeMisiones()
        .map((mision) => this.misionDTO(mision, estado, recomendada))
        .sort((a, b) => orden[a.estado] - orden[b.estado]);
      return {
        territorio: { codigo: ID_TERRITORIO, nombre: "Endocrinología" },
        mundo: { codigo: ID_MUNDO, nombre: "Medicina Interna" },
        misiones,
      };
    });
  }

  mision(id: string) {
    return enUnMomento((): MisionDetalle => {
      const estado = leerEstado();
      const mision =
        catalogoDeMisiones().find((candidata) => candidata.id === id) ?? noEncontrado();
      const competencias = this.competenciasActuales(estado);
      const paradas = mision.id === ID_ELENA ? paradasDeElena() : [];
      return {
        mision: this.misionDTO(mision, estado, this.recomendar(estado)),
        paradas: paradas.map((parada) => ({
          orden: parada.orden,
          tipo: "Caso" as const,
          titulo: parada.titulo,
          estado: "pendiente" as const,
        })),
        competencias: paradas.map((parada) =>
          competenciaDTO(competencias.find(({ id: c }) => c === parada.competencia)!),
        ),
      };
    });
  }

  // --- Jugar una misión ----------------------------------------------------------------------

  iniciarSesion(misionId: string) {
    return enUnMomento((): Sesion => {
      if (misionId !== ID_ELENA) {
        if (!catalogoDeMisiones().some(({ id }) => id === misionId)) noEncontrado();
        conflicto("Esta misión estará disponible muy pronto");
      }
      const estado = leerEstado();
      // ELEGIR-VARIANTE de la demo: la variante de la parada 1 cuya P queda más cerca del 75 %.
      const theta = this.competenciasIniciales(estado.alumno).find(
        ({ id }) => id === "interpretacion",
      )!.theta;
      const candidatas = variantesDeElena.map((v) => ({ ...v, difficulty: v.dificultad }));
      const variante = closestToTarget(theta, candidatas).id;
      const sesion: SesionDemo = {
        id: `demo-${Date.now().toString(36)}`,
        alumno: estado.alumno,
        variante,
        inicio: Date.now(),
        mostradas: {},
        respuestas: [],
      };
      estado.sesiones.push(sesion);
      guardarEstado(estado);
      return this.sesionDTO(sesion, estado);
    });
  }

  sesion(id: string) {
    return enUnMomento(() => {
      const estado = leerEstado();
      return this.sesionDTO(this.buscarSesion(estado, id), estado);
    });
  }

  parada(sesionId: string, orden: number) {
    return enUnMomento((): Parada => {
      const estado = leerEstado();
      const sesion = this.buscarSesion(estado, sesionId);
      const paradas = paradasDeElena();
      const parada = paradas.find((candidata) => candidata.orden === orden) ?? noEncontrado();
      if (orden > sesion.respuestas.length + 1) conflicto("Responde primero la parada anterior");
      if (!sesion.fin && sesion.mostradas[orden] === undefined) {
        sesion.mostradas[orden] = Date.now();
        guardarEstado(estado);
      }

      const variante = orden === 1 ? sesion.variante : "estandar";
      const respuesta = sesion.respuestas.find((r) => r.orden === orden);
      const nombre = variantesDeElena.find(({ id }) => id === variante)!.nombre;
      const theta = this.competenciasIniciales(sesion.alumno).find(
        ({ id }) => id === "interpretacion",
      )!.theta;
      return {
        sesion_id: sesion.id,
        orden,
        total: paradas.length,
        tipo: "Caso" as const,
        titulo: parada.titulo,
        enunciado: parada.enunciado,
        paciente: {
          alias: pacienteDeElena().nombre,
          edad: pacienteDeElena().edad,
          unidad_edad: "Años",
          sexo: "Femenino",
          motivo_consulta: pacienteDeElena().motivo,
          contexto_asistencial: "Consulta ambulatoria",
        },
        opciones: parada.opciones.map((opcion, indice) => ({
          id: opcion.id,
          orden: indice + 1,
          texto: opcion.texto,
        })),
        datos: datosDeElena(variante, orden).map((fila, indice): Dato => ({
          ...fila,
          funcion: "Esencial",
          orden: indice + 1,
        })),
        variante: {
          nombre,
          pide_confianza: true,
          permite_no_se: true,
          tiempo_estimado_s: SEGUNDOS_POR_PARADA,
        },
        eleccion: {
          motivo: "deja tu probabilidad de acierto más cerca del 75 %",
          probabilidad: Math.round(probability(theta, this.dificultad(sesion, 1)) * PORCENTAJE),
          hubo_alternativas: orden === 1,
        },
        mostrada_en: new Date(sesion.mostradas[orden] ?? Date.now()).toISOString(),
        respondida: Boolean(respuesta),
        correccion: respuesta ? this.correccion(sesion, parada, respuesta) : undefined,
      };
    });
  }

  enviarIntento(sesionId: string, intento: EnviarIntento) {
    return enUnMomento((): Intento => {
      const estado = leerEstado();
      const sesion = this.buscarSesion(estado, sesionId);
      const paradas = paradasDeElena();
      const parada = paradas.find(({ orden }) => orden === intento.orden) ?? noEncontrado();
      if (sesion.fin) conflicto("Esta sesión ya terminó");
      if (sesion.respuestas.some(({ orden }) => orden === intento.orden))
        conflicto("Esta parada ya tiene una respuesta registrada");
      if (
        intento.tipo_respuesta === "Opción" &&
        !parada.opciones.some(({ id }) => id === intento.opcion_id)
      ) {
        throw new ErrorDeApi(
          400,
          "validacion",
          "Esa opción no pertenece a la pregunta de esta parada.",
          "opcion_id",
        );
      }

      const ahora = Date.now();
      const respuesta: RespuestaDemo = {
        orden: intento.orden,
        tipo: intento.tipo_respuesta,
        opcionId:
          intento.tipo_respuesta === "Opción" ? (intento.opcion_id ?? undefined) : undefined,
        confianza:
          intento.tipo_respuesta === "Opción"
            ? (intento.confianza ?? "No recogida")
            : "No recogida",
        mostradaEn: sesion.mostradas[intento.orden] ?? ahora,
        respondidaEn: ahora,
      };
      sesion.respuestas.push(respuesta);
      const finalizada = sesion.respuestas.length === paradas.length;
      if (finalizada) sesion.fin = ahora;
      guardarEstado(estado);

      return {
        orden: intento.orden,
        sesion_finalizada: finalizada,
        siguiente_orden: finalizada ? undefined : intento.orden + 1,
        correccion: this.correccion(sesion, parada, respuesta),
      };
    });
  }

  resultado(sesionId: string) {
    return enUnMomento((): Resultado => {
      const estado = leerEstado();
      if (sesionId.startsWith("ejemplo-")) return this.resultadoDeEjemplo(sesionId, estado);
      const sesion = this.buscarSesion(estado, sesionId);
      if (!sesion.fin)
        conflicto("El resultado estará disponible cuando termines todas las paradas");
      const paradas = paradasDeElena();
      const antes = this.competenciasIniciales(sesion.alumno);
      const despues = this.repetir(sesion);
      const resumen = {
        total: 0,
        correctas: 0,
        incorrectas: 0,
        no_se: 0,
        omitidas: 0,
        tiempo_total_s: 0,
        tiempo_estimado_s: 0,
      };
      const resueltas = sesion.respuestas.map((respuesta) => {
        const parada = paradas.find(({ orden }) => orden === respuesta.orden)!;
        const correccion = this.correccion(sesion, parada, respuesta);
        resumen.total++;
        resumen.tiempo_total_s += correccion.tiempo_s;
        resumen.tiempo_estimado_s += SEGUNDOS_POR_PARADA;
        if (correccion.resultado === "Correcta") resumen.correctas++;
        else if (correccion.resultado === "Incorrecta") resumen.incorrectas++;
        else if (correccion.resultado === NO_SE) resumen.no_se++;
        else resumen.omitidas++;
        return {
          orden: parada.orden,
          tipo: "Caso" as const,
          titulo: parada.titulo,
          enunciado: parada.enunciado,
          respuesta_texto:
            parada.opciones.find(({ id }) => id === respuesta.opcionId)?.texto ?? respuesta.tipo,
          tiempo_estimado_s: SEGUNDOS_POR_PARADA,
          correccion,
        };
      });
      return {
        sesion_id: sesion.id,
        mision: this.misionDTO(catalogoDeMisiones()[0], estado, null),
        resumen,
        paradas: resueltas,
        competencias: paradas.map((parada) => ({
          antes: competenciaDTO(antes.find(({ id }) => id === parada.competencia)!),
          despues: competenciaDTO(despues.find(({ id }) => id === parada.competencia)!),
        })),
        // La demo sin servidor no trae perlas: son contenido del banco real.
        perlas: [],
        feedback: sesion.feedback,
      };
    });
  }

  /** La demo sin servidor no tiene bienvenida: entra directo al inicio. */
  estadoDelAlumno() {
    return enUnMomento(() => ({ bienvenida_pendiente: false }));
  }

  completarBienvenida() {
    return enUnMomento(() => undefined);
  }

  refuerzoExplicado() {
    return enUnMomento(() => undefined);
  }

  /** La demo sin servidor no tiene tutorial: no hay nada que apagar. */
  completarTutorial() {
    return enUnMomento(() => undefined);
  }

  calificar(sesionId: string, feedback: FeedbackDeSesion) {
    return enUnMomento(() => {
      if (feedback.calificacion < 1 || feedback.calificacion > 5) {
        throw new ErrorDeApi(400, "validacion", "Debe ser un número entre 1 y 5.", "calificacion");
      }
      const estado = leerEstado();
      const sesion = this.buscarSesion(estado, sesionId);
      if (!sesion.fin) conflicto("Podrás calificar la misión cuando la termines");
      sesion.feedback = {
        calificacion: feedback.calificacion,
        comentario: feedback.comentario?.trim() || undefined,
      };
      guardarEstado(estado);
      return sesion.feedback;
    });
  }

  // --- Progreso ------------------------------------------------------------------------------

  siguienteCaso() {
    return enUnMomento((): SiguienteCaso => {
      const estado = leerEstado();
      const recomendada = this.recomendar(estado);
      const mision = catalogoDeMisiones().find(({ id }) => id === recomendada.misionId)!;
      return {
        mision: this.misionDTO(mision, estado, recomendada),
        motivo: recomendada.motivo,
        regla: "cercana_a_tu_nivel",
        probabilidad: recomendada.probabilidad ?? 0,
      };
    });
  }

  progreso() {
    return enUnMomento((): Progreso => {
      const estado = leerEstado();
      const decisiones = this.historial(estado);
      const correctas = decisiones.filter(({ correct }) => correct).length;
      const noSe = decisiones.filter(({ answer }) => answer === NO_SE).length;
      const segundos = decisiones.reduce((suma, { seconds }) => suma + seconds, 0);
      const completadas = new Set(decisiones.map(({ caseName }) => caseName)).size;

      const errores = new Map<string, { veces: number; casos: string[] }>();
      for (const { errorTitle, caseName } of decisiones) {
        if (!errorTitle) continue;
        const entrada = errores.get(errorTitle) ?? { veces: 0, casos: [] };
        entrada.veces += 1;
        if (!entrada.casos.includes(caseName)) entrada.casos.push(caseName);
        errores.set(errorTitle, entrada);
      }

      return {
        resumen: {
          respuestas: decisiones.length,
          correctas,
          incorrectas: decisiones.length - correctas - noSe,
          no_se: noSe,
          tiempo_medio_s: decisiones.length ? Math.round(segundos / decisiones.length) : 0,
          tiempo_estimado_medio_s: SEGUNDOS_POR_PARADA,
          muy_seguro_y_erro: decisiones.filter(
            ({ confidence, correct }) => confidence === "Mucho" && !correct,
          ).length,
        },
        avance: [
          {
            territorio: { codigo: ID_TERRITORIO, nombre: "Endocrinología" },
            mundo: "Medicina Interna",
            completadas,
            total: catalogoDeMisiones().length,
          },
        ],
        competencias: this.competenciasActuales(estado).map(competenciaDTO),
        historial: decisiones.map((decision) => ({
          sesion_id:
            decision.caseName === "Elena"
              ? (this.ultimaSesion(estado)?.id ?? "")
              : `ejemplo-${decision.caseName}`,
          // La demo solo guarda sesiones terminadas.
          sesion_finalizada: true,
          mision_titulo:
            catalogoDeMisiones().find(
              ({ paciente, casoDeEjemplo }) => (casoDeEjemplo ?? paciente) === decision.caseName,
            )?.titulo ?? decision.caseName,
          paciente: decision.caseName,
          perfil_paciente: perfilDelCaso(decision.caseName),
          orden: decision.stop,
          titulo: paradasDeElena()[decision.stop - 1]?.titulo ?? `Parada ${decision.stop}`,
          competencia_codigo: decision.competencyId,
          tipo_respuesta: decision.answer === NO_SE ? ("No sé" as const) : ("Opción" as const),
          resultado:
            decision.answer === NO_SE
              ? ("No sé" as const)
              : decision.correct
                ? ("Correcta" as const)
                : ("Incorrecta" as const),
          confianza: (["Poco", "Algo", "Mucho"].includes(decision.confidence)
            ? decision.confidence
            : "No recogida") as Competencia["estado"] & never,
          tiempo_s: decision.seconds,
          respondido_en: new Date(decision.at).toISOString(),
          nivel_despues: Math.round(sigma(decision.thetaAfter) * PORCENTAJE),
          error_probable: decision.correct ? undefined : decision.errorTitle,
        })),
        confianza: ["Poco", "Algo", "Mucho"].map((nivel) => {
          const elegidas = decisiones.filter(({ confidence }) => confidence === nivel);
          return {
            nivel: nivel as "Poco",
            total: elegidas.length,
            correctas: elegidas.filter(({ correct }) => correct).length,
          };
        }),
        errores: [...errores]
          .map(([titulo, { veces, casos }]) => ({
            codigo: titulo,
            titulo,
            veces,
            casos: casos.map(perfilDelCaso),
            para_recordar: paradasDeElena().find(({ opciones }) =>
              opciones.some(({ error }) => error === titulo),
            )?.recordatorio,
          }))
          .sort((a, b) => b.veces - a.veces),
        decisiones: this.decisionesDelSistema(estado),
      };
    });
  }

  // --- Administración: sin backend no hay base que cargar ------------------------------------

  importar(): Promise<never> {
    return Promise.reject(
      new ErrorDeApi(
        503,
        "sin_backend",
        "La carga del banco necesita el servidor. Esta versión de demostración funciona sin backend.",
      ),
    );
  }

  importaciones() {
    return enUnMomento(() => ({ importaciones: [] }));
  }

  // --- Cálculos de la demo -------------------------------------------------------------------

  /** Competencias de partida del alumno elegido (con los datos de desarrollo si los hay). */
  private competenciasIniciales(alumno: IdAlumno): CompetencyState[] {
    const fixture = progressFixture(datosDeDesarrollo());
    const base = fixture
      ? seedCompetencies.map((competencia) => {
          const propias = fixture.filter(({ competencyId }) => competencyId === competencia.id);
          return { ...competencia, n: propias.length, theta: propias.at(-1)?.thetaAfter ?? 0 };
        })
      : seedCompetencies;
    const theta = ALUMNOS_DEMO.find(({ id }) => id === alumno)?.thetaInterpretacion;
    return base.map((competencia) => {
      const nombrada =
        usarPeorCaso() && competencia.id === "interpretacion"
          ? { ...competencia, name: worstCompetencyName }
          : competencia;
      return nombrada.id === "interpretacion" && theta !== undefined
        ? { ...nombrada, theta }
        : nombrada;
    });
  }

  /** d de una parada de la sesión: la 1 depende de la variante elegida. */
  private dificultad(sesion: SesionDemo, orden: number) {
    if (orden === 1) return variantesDeElena.find(({ id }) => id === sesion.variante)!.dificultad;
    return paradasDeElena()[orden - 1].dificultad;
  }

  /** Repite las respuestas de una sesión sobre el nivel de partida (hasta `hasta` incluida). */
  private repetir(sesion: SesionDemo, hasta = Infinity): CompetencyState[] {
    return sesion.respuestas
      .filter(({ orden, tipo }) => orden <= hasta && tipo !== "Omisión")
      .reduce((competencias, respuesta) => {
        const parada = paradasDeElena()[respuesta.orden - 1];
        const correcta =
          parada.opciones.find(({ id }) => id === respuesta.opcionId)?.correcta === true;
        return competencias.map((competencia) =>
          competencia.id === parada.competencia
            ? applyAnswer(competencia, correcta, this.dificultad(sesion, respuesta.orden))
            : competencia,
        );
      }, this.competenciasIniciales(sesion.alumno));
  }

  /** La última sesión de Elena del alumno elegido. Cada intento empieza de nuevo de la semilla. */
  private ultimaSesion(estado: EstadoDemo) {
    return estado.sesiones.filter(({ alumno }) => alumno === estado.alumno).at(-1);
  }

  private competenciasActuales(estado: EstadoDemo) {
    const sesion = this.ultimaSesion(estado);
    return sesion ? this.repetir(sesion) : this.competenciasIniciales(estado.alumno);
  }

  /** El historial de ejemplo más las respuestas de la última sesión de Elena. */
  private historial(estado: EstadoDemo): Decision[] {
    const base = progressFixture(datosDeDesarrollo()) ?? seededDecisions;
    const sesion = this.ultimaSesion(estado);
    if (!sesion) return base;
    const jugadas = sesion.respuestas
      .filter(({ tipo }) => tipo !== "Omisión")
      .map((respuesta): Decision => {
        const parada = paradasDeElena()[respuesta.orden - 1];
        const opcion = parada.opciones.find(({ id }) => id === respuesta.opcionId);
        const despues = this.repetir(sesion, respuesta.orden).find(
          ({ id }) => id === parada.competencia,
        )!;
        return {
          caseName: "Elena",
          stop: respuesta.orden,
          at: respuesta.respondidaEn,
          competencyId: parada.competencia,
          correct: opcion?.correcta === true,
          answer: respuesta.tipo === "No sé" ? NO_SE : (opcion?.texto ?? ""),
          confidence: respuesta.tipo === "No sé" ? NO_SE : respuesta.confianza,
          seconds: Math.max(1, Math.round((respuesta.respondidaEn - respuesta.mostradaEn) / 1000)),
          thetaAfter: despues.theta,
          errorTitle: opcion?.correcta ? undefined : opcion?.error,
        };
      });
    return [...base, ...jugadas];
  }

  /** RECOMENDAR-MISIÓN de la demo: Elena hasta terminarla; después, el candidato más cercano al 75 %. */
  private recomendar(estado: EstadoDemo): {
    misionId: string;
    motivo: string;
    probabilidad?: number;
  } {
    const sesion = this.ultimaSesion(estado);
    if (!sesion?.fin) {
      return {
        misionId: ID_ELENA,
        motivo: "aún no tenemos evidencia de cómo interpretas resultados de pruebas",
      };
    }
    const delCaso = this.competenciasActuales(estado).filter(({ id }) =>
      paradasDeElena().some((p) => p.competencia === id),
    );
    const elegido = recommendCase(delCaso, candidatosSiguientes)!;
    return {
      misionId: elegido.candidate.misionId,
      motivo: elegido.candidate.reason,
      probabilidad: Math.round(elegido.chance * PORCENTAJE),
    };
  }

  private decisionesDelSistema(estado: EstadoDemo) {
    if (datosDeDesarrollo() === "many") {
      return manySystemDecisions().map((d) => ({
        tipo: d.kind,
        eleccion: d.choice,
        motivo: d.reason,
        probabilidad: d.chance,
        fecha: new Date().toISOString(),
      }));
    }
    if (progressFixture(datosDeDesarrollo())) return [];
    const ahora = new Date().toISOString();
    const lista = seededSystemDecisions.map((d) => ({
      tipo: d.kind,
      eleccion: d.choice,
      motivo: d.reason,
      probabilidad: d.chance,
      fecha: ahora,
    }));
    const sesion = this.ultimaSesion(estado);
    if (sesion) {
      const theta = this.competenciasIniciales(sesion.alumno).find(
        ({ id }) => id === "interpretacion",
      )!.theta;
      const nombre = variantesDeElena.find(({ id }) => id === sesion.variante)!.nombre;
      lista.push({
        tipo: "Variante",
        eleccion: `${pacienteDeElena().nombre}, parada 1: versión ${nombre.toLowerCase()}`,
        motivo: `deja tu probabilidad de acierto más cerca del ${META_PORCENTAJE} %`,
        probabilidad: Math.round(probability(theta, this.dificultad(sesion, 1)) * PORCENTAJE),
        fecha: new Date(sesion.inicio).toISOString(),
      });
      if (sesion.fin) {
        const recomendada = this.recomendar(estado);
        lista.push({
          tipo: "Siguiente misión",
          eleccion: catalogoDeMisiones().find(({ id }) => id === recomendada.misionId)!.paciente,
          motivo: recomendada.motivo,
          probabilidad: recomendada.probabilidad,
          fecha: new Date(sesion.fin).toISOString(),
        });
      }
    }
    return lista.reverse(); // la más reciente primero, como la API
  }

  // --- De la demo a la forma de la API --------------------------------------------------------

  private buscarSesion(estado: EstadoDemo, id: string) {
    return estado.sesiones.find((sesion) => sesion.id === id) ?? noEncontrado();
  }

  private misionDTO(
    mision: MisionDemo,
    estado: EstadoDemo,
    recomendada: { misionId: string; motivo: string } | null,
  ): Mision {
    const jugable = mision.id === ID_ELENA;
    const sesion = jugable
      ? estado.sesiones.filter((s) => s.alumno === estado.alumno && s.fin).at(-1)
      : undefined;
    const ejemplo = mision.casoDeEjemplo
      ? (progressFixture(datosDeDesarrollo()) ?? seededDecisions).filter(
          ({ caseName }) => caseName === mision.casoDeEjemplo,
        )
      : [];
    const marcas = sesion
      ? sesion.respuestas.map(
          (r) => this.correccion(sesion, paradasDeElena()[r.orden - 1], r).resultado ?? "Omisión",
        )
      : ejemplo.map(({ correct, answer }) =>
          answer === NO_SE ? "No sé" : correct ? "Correcta" : "Incorrecta",
        );
    const ultima = sesion?.id ?? (ejemplo.length ? `ejemplo-${mision.casoDeEjemplo}` : undefined);
    const esRecomendada = recomendada?.misionId === mision.id;
    return {
      id: mision.id,
      codigo: mision.codigo,
      titulo_publico: mision.titulo,
      paciente: {
        alias: mision.paciente,
        edad: mision.edad,
        unidad_edad: "Años",
        sexo: mision.sexo,
      },
      // Una misión sin paradas no se puede jugar: la interfaz muestra «Disponible muy pronto».
      paradas: jugable ? paradasDeElena().length : 0,
      tiempo_estimado_s: jugable ? paradasDeElena().length * SEGUNDOS_POR_PARADA : 0,
      nivel_progresion: mision.nivel,
      estado: esRecomendada ? "Recomendada" : ultima ? "Completada" : "Disponible",
      motivo: esRecomendada ? recomendada!.motivo : undefined,
      ultima_sesion_id: ultima,
      marcas: marcas as Mision["marcas"],
      territorio: { codigo: ID_TERRITORIO, nombre: "Endocrinología" },
      mundo: { codigo: ID_MUNDO, nombre: "Medicina Interna" },
    };
  }

  private sesionDTO(sesion: SesionDemo, estado: EstadoDemo): Sesion {
    const paradas = paradasDeElena();
    const actual = sesion.fin ? 0 : sesion.respuestas.length + 1;
    return {
      id: sesion.id,
      estado: sesion.fin ? "Finalizada" : "En curso",
      mision: this.misionDTO(catalogoDeMisiones()[0], estado, null),
      feedback_aprendizaje: FEEDBACK_TRAS_CONFIRMAR,
      tutorial_pendiente: false,
      paradas: paradas.map((parada) => {
        const respuesta = sesion.respuestas.find(({ orden }) => orden === parada.orden);
        return {
          orden: parada.orden,
          tipo: "Caso" as const,
          titulo: parada.titulo,
          estado: respuesta
            ? ("respondida" as const)
            : parada.orden === actual
              ? ("actual" as const)
              : ("pendiente" as const),
          resultado: respuesta
            ? (this.correccion(sesion, parada, respuesta).resultado ?? "Omisión")
            : undefined,
        };
      }),
      parada_actual: actual,
      inicio: new Date(sesion.inicio).toISOString(),
    };
  }

  private correccion(sesion: SesionDemo, parada: ParadaDemo, respuesta: RespuestaDemo): Correccion {
    const elegida = parada.opciones.find(({ id }) => id === respuesta.opcionId);
    const correcta = parada.opciones.find(({ correcta }) => correcta)!;
    const antes = this.repetir(sesion, respuesta.orden - 1).find(
      ({ id }) => id === parada.competencia,
    )!;
    const despues = this.repetir(sesion, respuesta.orden).find(
      ({ id }) => id === parada.competencia,
    )!;
    return {
      tipo_respuesta: respuesta.tipo,
      resultado:
        respuesta.tipo === "Omisión"
          ? undefined
          : respuesta.tipo === "No sé"
            ? "No sé"
            : elegida?.correcta
              ? "Correcta"
              : "Incorrecta",
      opciones: parada.opciones.map((opcion, indice) => ({
        id: opcion.id,
        orden: indice + 1,
        texto: opcion.texto,
        es_correcta: opcion.correcta === true,
        explicacion: opcion.explicacion,
        elegida: opcion.id === respuesta.opcionId,
        error_probable:
          opcion.id === respuesta.opcionId && !opcion.correcta ? opcion.error : undefined,
      })),
      explicacion: correcta.explicacion,
      para_recordar: parada.recordatorio,
      confianza: respuesta.confianza as Correccion["confianza"],
      tiempo_s: Math.max(1, Math.round((respuesta.respondidaEn - respuesta.mostradaEn) / 1000)),
      competencia:
        respuesta.tipo === "Omisión"
          ? undefined
          : { antes: competenciaDTO(antes), despues: competenciaDTO(despues) },
    };
  }

  /** El resultado de un caso del historial de ejemplo (Lucía, Marta): solo las cuentas. */
  private resultadoDeEjemplo(sesionId: string, estado: EstadoDemo): Resultado {
    const caso = sesionId.replace(/^ejemplo-/, "");
    const mision =
      catalogoDeMisiones().find(({ casoDeEjemplo }) => casoDeEjemplo === caso) ?? noEncontrado();
    const decisiones = (progressFixture(datosDeDesarrollo()) ?? seededDecisions).filter(
      ({ caseName }) => caseName === caso,
    );
    const correctas = decisiones.filter(({ correct }) => correct).length;
    const noSe = decisiones.filter(({ answer }) => answer === NO_SE).length;
    return {
      sesion_id: sesionId,
      mision: this.misionDTO(mision, estado, null),
      resumen: {
        total: decisiones.length,
        correctas,
        incorrectas: decisiones.length - correctas - noSe,
        no_se: noSe,
        omitidas: 0,
        tiempo_total_s: decisiones.reduce((suma, { seconds }) => suma + seconds, 0),
        tiempo_estimado_s: decisiones.length * SEGUNDOS_POR_PARADA,
      },
      paradas: decisiones.map((decision) => ({
        orden: decision.stop,
        tipo: "Caso" as const,
        titulo: `Parada ${decision.stop}`,
        enunciado: "",
        respuesta_texto:
          decision.answer || (decision.correct ? "Respuesta correcta" : "Respuesta incorrecta"),
        tiempo_estimado_s: SEGUNDOS_POR_PARADA,
        correccion: {
          tipo_respuesta: decision.answer === NO_SE ? "No sé" : "Opción",
          resultado:
            decision.answer === NO_SE ? "No sé" : decision.correct ? "Correcta" : "Incorrecta",
          opciones: [],
          explicacion: "",
          confianza: "No recogida",
          tiempo_s: decision.seconds,
        },
      })),
      competencias: [],
      perlas: [],
    };
  }
}

/** Una competencia de la demo con la forma de la API. */
function competenciaDTO(competencia: CompetencyState): Competencia {
  const { label, hasEvidence, progress } = describeCompetency(competencia);
  return {
    codigo: competencia.id,
    nombre: competencia.name,
    theta: competencia.theta,
    respuestas: competencia.n,
    nivel: Math.round(progress * PORCENTAJE),
    estado: label as Competencia["estado"],
    tiene_evidencia: hasEvidence,
  };
}
