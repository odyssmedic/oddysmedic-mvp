// Paquete service · el reinicio del progreso de los alumnos.
//
// Capa: servicio.
// Responsabilidad: dejar la base «como recién cargada»: sin ningún progreso de alumnos y con
// cada variante en la calibración con que el banco la dejó (d inicial y n = 0). Es la regla de
// negocio de la operación; el SQL vive en repository.ReinicioPG.
//
// Por qué existe: el motor MUEVE la dificultad (d) y cuenta las respuestas (n) de cada variante
// con cada respuesta de cualquier alumno. Tras probar la aplicación a mano o con pruebas
// automáticas, esos valores ya no son los del banco; este servicio los devuelve a su punto de
// partida sin recargar el Excel.
package service

import (
	"context"
	"fmt"

	"oddysmedic/internal/model"
	"oddysmedic/internal/motor"
	"oddysmedic/internal/repository"
)

// ReinicioService reinicia el progreso.
type ReinicioService struct {
	transacciones repository.Transaccionador
	reinicio      repository.ReinicioRepository
}

// NuevoReinicioService construye el servicio.
//
// Parámetros: transacciones, para que borrar y restaurar sea todo o nada; reinicio, el repositorio.
func NuevoReinicioService(transacciones repository.Transaccionador, reinicio repository.ReinicioRepository) *ReinicioService {
	return &ReinicioService{transacciones: transacciones, reinicio: reinicio}
}

// Resumen dice cuánto progreso hay ahora mismo (lo que Reiniciar borraría).
//
// Parámetro: ctx. Devuelve las cuentas por tabla.
// Errores: fallo de la base.
func (s *ReinicioService) Resumen(ctx context.Context) (model.ResumenDeProgreso, error) {
	return s.reinicio.ContarProgreso(ctx)
}

// Reiniciar borra todo el progreso de los alumnos y devuelve cada variante a su d inicial con
// n_respuestas = 0. No toca el contenido cargado.
//
// Parámetro: ctx.
// Devuelve lo que se borró y cuántas variantes se restauraron.
// Errores: fallo de la base, o una variante con dificultad editorial desconocida. En cualquier
// error no se cambia nada (todo ocurre en una transacción).
// El d inicial lo calcula motor.DificultadInicial, la MISMA función con la que el importador
// lo calculó al cargar el banco: así la regla («Básica −1, Intermedia 0, Avanzada +1; la
// guiada −0,5») vive en un solo sitio.
func (s *ReinicioService) Reiniciar(ctx context.Context) (model.ResultadoDelReinicio, error) {
	var resultado model.ResultadoDelReinicio
	err := s.transacciones.EnTransaccion(ctx, func(ctx context.Context) error {
		borrado, err := s.reinicio.ContarProgreso(ctx)
		if err != nil {
			return err
		}
		if err := s.reinicio.BorrarProgreso(ctx); err != nil {
			return err
		}
		variantes, err := s.reinicio.VariantesParaReiniciar(ctx)
		if err != nil {
			return err
		}
		for _, variante := range variantes {
			inicial, err := motor.DificultadInicial(variante.DificultadEditorial, motor.EsVarianteGuiada(variante.Nombre))
			if err != nil {
				return fmt.Errorf("variante %s: %w", variante.ID, err)
			}
			if err := s.reinicio.RestaurarCalibracion(ctx, variante.ID, inicial); err != nil {
				return err
			}
		}
		resultado = model.ResultadoDelReinicio{Borrado: borrado, VariantesRestauradas: len(variantes)}
		return nil
	})
	if err != nil {
		return model.ResultadoDelReinicio{}, fmt.Errorf("reiniciar el progreso: %w", err)
	}
	return resultado, nil
}
