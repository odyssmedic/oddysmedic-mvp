// Capa api: el «arranque en frío» del servidor.
//
// Responsabilidad: el plan gratis de Render apaga la API tras 15 minutos sin visitas y tarda cerca de
// un minuto en volver. Antes de la primera petición (y si pasó un rato desde la última) se comprueba
// GET /api/salud; si tarda o falla, se avisa a la pantalla («Despertando el servidor…») y se
// reintenta solo. Las demás peticiones esperan aquí, así que nunca hay que repetir un POST.
//
// Sin React: se puede probar solo (e2e/demo/despertar.spec.ts).

export type EstadoDelServidor = "listo" | "despertando";

/** Tiempos del arranque en frío, en milisegundos. Se pueden acortar en las pruebas. */
export type Tiempos = {
  /** Sin respuestas durante este tiempo, se vuelve a comprobar (menos que los 15 min de Render). */
  vigencia: number;
  /** Si la comprobación tarda más que esto, se muestra el aviso. */
  avisoTras: number;
  /** Plazo de un intento. */
  plazoDeIntento: number;
  /** Pausa entre intentos fallidos. */
  pausa: number;
  /** A partir de aquí se deja de insistir: la petición real mostrará su propio error. */
  rendirseTras: number;
};

const TIEMPOS_POR_DEFECTO: Tiempos = {
  vigencia: 10 * 60_000,
  avisoTras: 3_000,
  plazoDeIntento: 70_000,
  pausa: 3_000,
  rendirseTras: 90_000,
};

export type Despertador = {
  /** Resuelve cuando el servidor responde (o tras rendirse). */
  asegurar: () => Promise<void>;
  /** Anota que el servidor acaba de responder. */
  registrarRespuesta: () => void;
  estado: () => EstadoDelServidor;
  /** Avisa de cada cambio de estado; devuelve cómo dejar de escuchar. */
  suscribir: (oyente: () => void) => () => void;
};

export function crearDespertador({
  comprobar,
  ahora = () => Date.now(),
  tiempos = {},
}: {
  /** Pide GET /api/salud. Debe rechazar (o devolver ok=false) si el servidor no está listo. */
  comprobar: (señal: AbortSignal) => Promise<{ ok: boolean }>;
  ahora?: () => number;
  tiempos?: Partial<Tiempos>;
}): Despertador {
  const t = { ...TIEMPOS_POR_DEFECTO, ...tiempos };
  let ultimaRespuesta = Number.NEGATIVE_INFINITY;
  let enCurso: Promise<void> | null = null;
  let estado: EstadoDelServidor = "listo";
  const oyentes = new Set<() => void>();

  function cambiar(nuevo: EstadoDelServidor) {
    if (estado === nuevo) return;
    estado = nuevo;
    oyentes.forEach((oyente) => oyente());
  }

  const esperar = (ms: number) => new Promise<void>((resolver) => setTimeout(resolver, ms));

  async function intento(): Promise<boolean> {
    const corte = new AbortController();
    const plazo = setTimeout(() => corte.abort(), t.plazoDeIntento);
    try {
      return (await comprobar(corte.signal)).ok;
    } catch {
      return false;
    } finally {
      clearTimeout(plazo);
    }
  }

  async function despertar() {
    const inicio = ahora();
    const aviso = setTimeout(() => cambiar("despertando"), t.avisoTras);
    try {
      for (;;) {
        if (await intento()) {
          ultimaRespuesta = ahora();
          return;
        }
        cambiar("despertando");
        if (ahora() - inicio >= t.rendirseTras) return;
        await esperar(t.pausa);
      }
    } finally {
      clearTimeout(aviso);
      cambiar("listo");
    }
  }

  return {
    asegurar() {
      if (ahora() - ultimaRespuesta < t.vigencia) return Promise.resolve();
      // Varias pantallas piden a la vez: comparten la misma comprobación.
      enCurso ??= despertar().finally(() => {
        enCurso = null;
      });
      return enCurso;
    },
    registrarRespuesta() {
      ultimaRespuesta = ahora();
    },
    estado: () => estado,
    suscribir(oyente) {
      oyentes.add(oyente);
      return () => oyentes.delete(oyente);
    },
  };
}
