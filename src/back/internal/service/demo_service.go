// Paquete service · los perfiles de la demo.
//
// Capa: servicio.
// Responsabilidad: la pantalla de entrada de la demo ofrece DOS perfiles en vez de un login:
//
//   - «Entrar como Bruno»: un alumno con mucho progreso, sembrado por `cmd/sembrar_bruno`.
//   - «Empezar como alumno nuevo»: un perfil vacío, para mostrar en vivo cómo arranca el motor,
//     con un botón «Reiniciar este perfil» que borra SOLO su progreso.
//
// ┌──────────────────────────────────────────────────────────────────────────────────────┐
// │ TEMPORAL hasta la Tarea 4 (inicio de sesión con Supabase).                             │
// │                                                                                        │
// │ Este es el ÚNICO servicio del back que sabe de los perfiles de la demo. Cuando exista  │
// │ el login real se borra este archivo, su controller (controller/demo_controller.go) y   │
// │ sus rutas /api/demo/*; el resto de la aplicación solo conoce un id de estudiante, que  │
// │ llega por middleware.EstudianteActual (también marcado TODO(auth)).                    │
// └──────────────────────────────────────────────────────────────────────────────────────┘
package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"oddysmedic/internal/dto"
	"oddysmedic/internal/model"
	"oddysmedic/internal/repository"
)

// Claves de los perfiles de la demo.
const (
	PerfilBruno = "bruno"
	PerfilNuevo = "nuevo"
)

// PerfilDeDemo define un perfil de la pantalla de entrada. Se exporta para que
// `cmd/sembrar_bruno` cree a Bruno con exactamente los mismos datos.
type PerfilDeDemo struct {
	Clave       string
	Nombre      string
	Correo      string
	Descripcion string
	// Reiniciable: «Reiniciar este perfil» solo se permite en el perfil vacío; si no, un clic
	// borraría la historia de Bruno.
	Reiniciable bool
	// SeCreaAlEntrar: si no existe, se crea al entrar (el perfil vacío). Bruno NO: lo siembra el
	// comando, porque su historia no se puede inventar al vuelo.
	SeCreaAlEntrar bool
}

// perfilesDeDemo es la lista de perfiles, en el orden en que se muestran.
var perfilesDeDemo = []PerfilDeDemo{
	{
		Clave: PerfilBruno, Nombre: "Bruno", Correo: "bruno@demo.oddysmedic.test",
		Descripcion: "Alumno con progreso avanzado: varias semanas de misiones, fuerte en unas competencias y flojo en otras.",
	},
	{
		Clave: PerfilNuevo, Nombre: "Alumno nuevo", Correo: "nuevo@demo.oddysmedic.test",
		Descripcion: "Perfil vacío: mira en vivo cómo el motor arranca desde cero. Se puede reiniciar.",
		Reiniciable: true, SeCreaAlEntrar: true,
	},
}

// PerfilDemoPorClave busca un perfil de la demo por su clave.
//
// Parámetro: clave («bruno» o «nuevo»). Devuelve el perfil y true; o false si no existe.
func PerfilDemoPorClave(clave string) (PerfilDeDemo, bool) {
	for _, perfil := range perfilesDeDemo {
		if perfil.Clave == clave {
			return perfil, true
		}
	}
	return PerfilDeDemo{}, false
}

// DemoService atiende la entrada por perfiles de la demo.
type DemoService struct {
	transacciones repository.Transaccionador
	estudiantes   repository.EstudianteRepository
	reinicio      repository.ReinicioRepository
}

// NuevoDemoService construye el servicio.
//
// Parámetros: transacciones, para que reiniciar un perfil sea todo o nada; estudiantes y reinicio,
// los repositorios que usa.
func NuevoDemoService(transacciones repository.Transaccionador, estudiantes repository.EstudianteRepository, reinicio repository.ReinicioRepository) *DemoService {
	return &DemoService{transacciones: transacciones, estudiantes: estudiantes, reinicio: reinicio}
}

// Perfiles devuelve las opciones de la pantalla de entrada.
//
// Parámetro: ctx. Devuelve los perfiles con si están disponibles.
// Errores: fallo de la base.
func (s *DemoService) Perfiles(ctx context.Context) (dto.PerfilesDemo, error) {
	respuesta := dto.PerfilesDemo{Perfiles: make([]dto.PerfilDemo, 0, len(perfilesDeDemo))}
	for _, perfil := range perfilesDeDemo {
		disponible := perfil.SeCreaAlEntrar
		if !disponible {
			_, err := s.estudiantes.BuscarPorCorreo(ctx, perfil.Correo)
			if err != nil && !errors.Is(err, model.ErrNoEncontrado) {
				return dto.PerfilesDemo{}, err
			}
			disponible = err == nil
		}
		respuesta.Perfiles = append(respuesta.Perfiles, dto.PerfilDemo{
			Perfil: perfil.Clave, Nombre: perfil.Nombre, Descripcion: perfil.Descripcion,
			Disponible: disponible, Reiniciable: perfil.Reiniciable,
		})
	}
	return respuesta, nil
}

// Entrar devuelve el id del estudiante de un perfil de la demo (creándolo si hace falta).
//
// Parámetros: ctx; clave del perfil.
// Devuelve el id y los datos del perfil.
// Errores: *model.ErrorDeValidacion si la clave no existe; model.ErrNoEncontrado si es Bruno y
// aún no se sembró.
// Existe para que la demo no tenga login: el navegador pide «entrar como X» y recibe el id que
// luego envía en X-Estudiante-Id.
func (s *DemoService) Entrar(ctx context.Context, clave string) (dto.EntradaDemo, error) {
	perfil, existe := PerfilDemoPorClave(clave)
	if !existe {
		return dto.EntradaDemo{}, model.NuevoErrorDeValidacion("perfil", "debe ser «"+PerfilBruno+"» o «"+PerfilNuevo+"»")
	}
	estudiante, err := s.estudiantes.BuscarPorCorreo(ctx, perfil.Correo)
	if errors.Is(err, model.ErrNoEncontrado) {
		if !perfil.SeCreaAlEntrar {
			return dto.EntradaDemo{}, fmt.Errorf("el perfil %s todavía no está sembrado (corre scripts/preparar_demo.sh): %w", perfil.Nombre, model.ErrNoEncontrado)
		}
		estudiante, err = s.estudiantes.CrearConPerfil(ctx, perfil.Nombre, perfil.Correo, time.Time{})
	}
	if err != nil {
		return dto.EntradaDemo{}, err
	}
	return dto.EntradaDemo{
		EstudianteID: estudiante.ID, Perfil: perfil.Clave, Nombre: perfil.Nombre, Reiniciable: perfil.Reiniciable,
	}, nil
}

// AsegurarPerfil devuelve el estudiante de un perfil de la demo, creándolo si no existe.
//
// Parámetros: ctx; clave; creadoEn, la fecha de alta si hay que crearlo (vacía = ahora).
// Devuelve el estudiante.
// Existe para que `cmd/sembrar_bruno` cree a Bruno (y al alumno nuevo) con los mismos datos
// que usa la pantalla de entrada.
func (s *DemoService) AsegurarPerfil(ctx context.Context, clave string, creadoEn time.Time) (model.Estudiante, error) {
	perfil, existe := PerfilDemoPorClave(clave)
	if !existe {
		return model.Estudiante{}, model.NuevoErrorDeValidacion("perfil", "perfil de demo desconocido: "+clave)
	}
	estudiante, err := s.estudiantes.BuscarPorCorreo(ctx, perfil.Correo)
	if errors.Is(err, model.ErrNoEncontrado) {
		return s.estudiantes.CrearConPerfil(ctx, perfil.Nombre, perfil.Correo, creadoEn)
	}
	return estudiante, err
}

// ReiniciarPerfil borra el progreso del estudiante que hace la petición, si es un perfil reiniciable.
//
// Parámetros: ctx; estudianteID, quien pidió el reinicio.
// Errores: model.ErrNoEncontrado si no existe; model.ErrConflicto si no es un perfil que se pueda
// reiniciar (por ejemplo Bruno o un alumno anónimo): así un clic nunca borra otra historia.
// Existe para «Reiniciar este perfil». Borra solo el progreso de ESE estudiante; la calibración de
// las variantes (d y n) es global y queda como está.
func (s *DemoService) ReiniciarPerfil(ctx context.Context, estudianteID string) error {
	estudiante, err := s.estudiantes.Obtener(ctx, estudianteID)
	if err != nil {
		return err
	}
	if !esPerfilReiniciable(estudiante) {
		return model.Conflicto("este perfil no se puede reiniciar")
	}
	return s.transacciones.EnTransaccion(ctx, func(ctx context.Context) error {
		return s.reinicio.BorrarProgresoDe(ctx, estudiante.ID)
	})
}

// esPerfilReiniciable dice si un estudiante es uno de los perfiles de la demo marcados como
// reiniciables (se reconoce por su correo).
func esPerfilReiniciable(estudiante model.Estudiante) bool {
	if estudiante.Correo == nil {
		return false
	}
	for _, perfil := range perfilesDeDemo {
		if perfil.Reiniciable && perfil.Correo == *estudiante.Correo {
			return true
		}
	}
	return false
}
