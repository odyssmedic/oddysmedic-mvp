// Unitaria (sin navegador): el despertador del servidor (arranque en frío del plan gratis).
import { expect, test } from "@playwright/test";
import { crearDespertador, type Despertador } from "../../src/api/despertar";

/** Tiempos cortos para no esperar minutos en la prueba. */
const RAPIDO = {
  avisoTras: 20,
  pausa: 10,
  plazoDeIntento: 200,
  rendirseTras: 300,
  vigencia: 1_000,
};

function estadosDe(despertador: Despertador) {
  const estados: string[] = [];
  despertador.suscribir(() => estados.push(despertador.estado()));
  return estados;
}

test("un servidor despierto no muestra ningún aviso y no se vuelve a comprobar", async () => {
  let comprobaciones = 0;
  const despertador = crearDespertador({
    comprobar: async () => ({ ok: (++comprobaciones, true) }),
    tiempos: RAPIDO,
  });
  const estados = estadosDe(despertador);
  await despertador.asegurar();
  await despertador.asegurar();
  expect(comprobaciones).toBe(1);
  expect(estados).toEqual([]);
});

test("si falla, avisa y reintenta solo hasta que responde", async () => {
  let comprobaciones = 0;
  const despertador = crearDespertador({
    comprobar: async () => {
      comprobaciones += 1;
      if (comprobaciones < 3) throw new Error("conexión rechazada");
      return { ok: true };
    },
    tiempos: RAPIDO,
  });
  const estados = estadosDe(despertador);
  await despertador.asegurar();
  expect(comprobaciones).toBe(3);
  expect(estados).toEqual(["despertando", "listo"]);
});

test("si tarda, avisa aunque el primer intento acabe bien", async () => {
  const despertador = crearDespertador({
    comprobar: () => new Promise((resolver) => setTimeout(() => resolver({ ok: true }), 60)),
    tiempos: RAPIDO,
  });
  const estados = estadosDe(despertador);
  await despertador.asegurar();
  expect(estados).toEqual(["despertando", "listo"]);
});

test("varias peticiones a la vez comparten la comprobación", async () => {
  let comprobaciones = 0;
  const despertador = crearDespertador({
    comprobar: () => new Promise((r) => setTimeout(() => r({ ok: (++comprobaciones, true) }), 30)),
    tiempos: RAPIDO,
  });
  await Promise.all([despertador.asegurar(), despertador.asegurar(), despertador.asegurar()]);
  expect(comprobaciones).toBe(1);
});

test("si nunca responde, se rinde y deja pasar (la petición real mostrará el error)", async () => {
  const despertador = crearDespertador({ comprobar: async () => ({ ok: false }), tiempos: RAPIDO });
  const estados = estadosDe(despertador);
  await despertador.asegurar();
  expect(estados).toEqual(["despertando", "listo"]);
});
