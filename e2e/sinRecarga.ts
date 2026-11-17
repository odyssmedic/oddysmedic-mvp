// Detector de recargas para las pruebas de navegación.
//
// Idea: una SPA cambia de pantalla sin volver a pedir el documento. Si el documento se recarga, todo lo
// que hubiera en `window` desaparece. Así que dejamos una marca en `window` al empezar y comprobamos
// después de cada paso que sigue ahí. Además contamos los eventos «load» de la página: no puede haber
// ninguno después de la carga inicial.
import { expect, type Page } from "@playwright/test";

const MARCA = "__oddysSinRecarga";

export type DetectorDeRecargas = {
  /** Falla si el documento se recargó desde que se creó el detector. */
  comprobar: (paso: string) => Promise<void>;
};

/**
 * Deja la marca en la página ya cargada y empieza a contar eventos «load».
 * Debe llamarse justo después del primer `page.goto`.
 */
export async function vigilarRecargas(page: Page): Promise<DetectorDeRecargas> {
  let cargas = 0;
  page.on("load", () => {
    cargas += 1;
  });
  await page.evaluate((marca) => {
    (window as unknown as Record<string, unknown>)[marca] = "viva";
  }, MARCA);

  return {
    async comprobar(paso: string) {
      const marca = await page.evaluate(
        (nombre) => (window as unknown as Record<string, unknown>)[nombre],
        MARCA,
      );
      expect(marca, `La página se recargó en el paso: ${paso}`).toBe("viva");
      expect(cargas, `Hubo un evento «load» nuevo en el paso: ${paso}`).toBe(0);
    },
  };
}
