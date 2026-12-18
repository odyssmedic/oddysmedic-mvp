// Paquete dto: los objetos de entrada y salida de la API.
//
// Capa: contrato HTTP (≈ las clases DTO / record de Java que se devuelven desde un
// @RestController).
// Responsabilidad: definir, campo por campo, el JSON que la API recibe y devuelve. Es el
// espejo en Go de docs/openapi.yaml: si cambias uno, cambia el otro.
//
// Reglas de este paquete:
//
//   - Los nombres JSON van en español y con guion bajo, igual que las columnas del DER
//     (titulo_publico, es_correcta).
//   - Un campo puntero con `omitempty` desaparece del JSON cuando no tiene valor.
//   - CONTRATO DE VISIBILIDAD: aquí no existe ningún campo para interpretacion_dato,
//     rol_problema, tema_codigo, objetivo, titulo_interno ni notas. Y `es_correcta` solo
//     existe en OpcionResuelta, que el servidor envía después de responder.
//
// Propio de Go: el texto entre comillas invertidas tras cada campo es una «etiqueta». El
// paquete encoding/json la lee para saber cómo llamar al campo en el JSON. Equivale a
// @JsonProperty de Jackson.
package dto

import "time"

// --- Errores ---

// Error es el cuerpo de toda respuesta de error.
type Error struct {
	// Codigo es estable y lo puede usar el front: no_encontrado, conflicto, validacion...
	Codigo string `json:"codigo"`
	// Mensaje está escrito para mostrarse a una persona.
	Mensaje string `json:"mensaje"`
	// Campo dice qué dato falló, solo en los errores de validación.
	Campo string `json:"campo,omitempty"`
}

// --- Estudiante ---

// Estudiante es la respuesta de POST /api/estudiantes.
type Estudiante struct {
	ID string `json:"id"`
}

// EstadoDelAlumno es la respuesta de GET /api/estado-del-alumno: lo que la interfaz necesita saber
// antes de mostrar el inicio.
type EstadoDelAlumno struct {
	// BienvenidaPendiente es true si el alumno aún no vio ni omitió las pantallas de bienvenida (D-48).
	BienvenidaPendiente bool `json:"bienvenida_pendiente"`
}

// --- Perfiles de la demo (TEMPORAL hasta la Tarea 4, el inicio de sesión real) ---

// PerfilDemo es una de las opciones de la pantalla de entrada: «Entrar como Bruno» o
// «Empezar como alumno nuevo».
type PerfilDemo struct {
	// Perfil es la clave del perfil: «bruno» o «nuevo».
	Perfil      string `json:"perfil"`
	Nombre      string `json:"nombre"`
	Descripcion string `json:"descripcion"`
	// Disponible es false si el perfil aún no existe en la base (Bruno hasta que se corra
	// scripts/preparar_demo.sh); entonces la pantalla avisa en vez de ofrecerlo.
	Disponible bool `json:"disponible"`
	// Reiniciable dice si «Reiniciar este perfil» puede borrar su progreso.
	Reiniciable bool `json:"reiniciable"`
}

// PerfilesDemo es la respuesta de GET /api/demo/perfiles.
type PerfilesDemo struct {
	Perfiles []PerfilDemo `json:"perfiles"`
}

// EntrarDemo es el cuerpo de POST /api/demo/entrar.
type EntrarDemo struct {
	Perfil string `json:"perfil"`
}

// EntradaDemo es la respuesta de POST /api/demo/entrar: con quién se entró.
type EntradaDemo struct {
	// EstudianteID es el id que el front guarda y envía en la cabecera X-Estudiante-Id.
	EstudianteID string `json:"estudiante_id"`
	Perfil       string `json:"perfil"`
	Nombre       string `json:"nombre"`
	Reiniciable  bool   `json:"reiniciable"`
}

// --- Navegación: mundos, territorios y misiones ---

// Mundo es un mundo del mapa.
type Mundo struct {
	Codigo      string `json:"codigo"`
	Nombre      string `json:"nombre"`
	Estado      string `json:"estado"` // Disponible o Próximamente
	Territorios int    `json:"territorios"`
	Misiones    int    `json:"misiones"`
}

// Mundos es la respuesta de GET /api/mundos.
type Mundos struct {
	Mundos []Mundo `json:"mundos"`
}

// Territorio es un territorio del mapa.
type Territorio struct {
	Codigo   string  `json:"codigo"`
	Nombre   string  `json:"nombre"`
	Estado   string  `json:"estado"`
	Icono    *string `json:"icono,omitempty"`
	Misiones int     `json:"misiones"`
}

// Referencia nombra un mundo o un territorio en las migas de navegación.
type Referencia struct {
	Codigo string `json:"codigo"`
	Nombre string `json:"nombre"`
}

// Territorios es la respuesta de GET /api/mundos/{codigo}/territorios.
type Territorios struct {
	Mundo       Referencia   `json:"mundo"`
	Territorios []Territorio `json:"territorios"`
}

// Paciente son los datos del paciente que se pueden mostrar antes de empezar la misión.
// `alias` viene siempre; `edad`, `unidad_edad` y `sexo` vienen cuando el caso los tiene
// definidos (D-35). `motivo_consulta` y `contexto_asistencial` dependen de la lista blanca.
type Paciente struct {
	Alias               string   `json:"alias"`
	Edad                *float64 `json:"edad,omitempty"`
	UnidadEdad          *string  `json:"unidad_edad,omitempty"`
	Sexo                *string  `json:"sexo,omitempty"`
	MotivoConsulta      *string  `json:"motivo_consulta,omitempty"`
	ContextoAsistencial *string  `json:"contexto_asistencial,omitempty"`
}

// Continuacion indica que una misión CONTINÚA la historia de un caso: antes hay otra misión del
// mismo caso, y esta muestra datos posteriores al diagnóstico (D-43).
type Continuacion struct {
	// AnteriorID y AnteriorTitulo son la misión visible que conviene jugar antes (si hay).
	AnteriorID     *string `json:"anterior_id,omitempty"`
	AnteriorTitulo *string `json:"anterior_titulo,omitempty"`
	// AnteriorCompletada dice si el alumno ya completó alguna misión anterior de esta historia.
	AnteriorCompletada bool `json:"anterior_completada"`
}

// Mision es una misión en la lista de un territorio o como siguiente misión.
type Mision struct {
	ID              string   `json:"id"`
	Codigo          string   `json:"codigo"`
	TituloPublico   string   `json:"titulo_publico"`
	Paciente        Paciente `json:"paciente"`
	Paradas         int      `json:"paradas"`
	TiempoEstimadoS int      `json:"tiempo_estimado_s"`
	NivelProgresion int      `json:"nivel_progresion"`
	// Estado para este alumno: Completada, Recomendada o Disponible.
	Estado string `json:"estado"`
	// Motivo explica por qué se recomienda; solo viene si el estado es Recomendada.
	Motivo string `json:"motivo,omitempty"`
	// UltimaSesionID permite abrir el resultado de la última vez que la jugó.
	UltimaSesionID *string `json:"ultima_sesion_id,omitempty"`
	// Marcas es el resultado de cada parada de esa última sesión.
	Marcas     []string   `json:"marcas"`
	Territorio Referencia `json:"territorio"`
	Mundo      Referencia `json:"mundo"`
	// Continuacion solo viene si la misión continúa la historia de un caso («Continúa la historia
	// de Elena»). No impide empezarla: solo avisa y sugiere empezar por la anterior.
	Continuacion *Continuacion `json:"continuacion,omitempty"`
}

// Misiones es la respuesta de GET /api/territorios/{codigo}/misiones.
type Misiones struct {
	Territorio Referencia `json:"territorio"`
	Mundo      Referencia `json:"mundo"`
	Misiones   []Mision   `json:"misiones"`
}

// ParadaDeRuta es un paso de la misión en la ruta que se dibuja en pantalla.
type ParadaDeRuta struct {
	Orden  int    `json:"orden"`
	Titulo string `json:"titulo"` // Diagnóstico, Tratamiento, Seguimiento... o «Refuerzo»
	// Tipo: «Caso» (una parada de la historia del paciente) o «Refuerzo» (una pregunta tipo
	// examen que se agrega al final de la misión cuando se falló alguna, D-45).
	Tipo string `json:"tipo"`
	// Estado: respondida, actual o pendiente.
	Estado string `json:"estado"`
	// Resultado de la parada. Solo viene cuando la corrección ya puede mostrarse.
	Resultado *string `json:"resultado,omitempty"`
}

// MisionDetalle es la respuesta de GET /api/misiones/{id}: la ficha antes de empezar.
type MisionDetalle struct {
	Mision       Mision         `json:"mision"`
	Paradas      []ParadaDeRuta `json:"paradas"`
	Competencias []Competencia  `json:"competencias"`
	// Diagnostico solo viene mientras el alumno está en la etapa de diagnóstico.
	Diagnostico *EtapaDeDiagnostico `json:"diagnostico,omitempty"`
}

// --- Competencias ---

// Competencia es el nivel del alumno en una competencia.
type Competencia struct {
	Codigo string `json:"codigo"`
	Nombre string `json:"nombre"`
	// Theta es θ, la habilidad estimada por el motor.
	Theta float64 `json:"theta"`
	// Respuestas es n, cuántas respuestas sustentan la estimación.
	Respuestas int `json:"respuestas"`
	// Nivel es σ(θ) en porcentaje (0 a 100): lo que la interfaz muestra como «nivel».
	Nivel int `json:"nivel"`
	// Estado: Sin evidencia suficiente, En progreso, Refuerzo sugerido o Adecuado.
	Estado string `json:"estado"`
	// TieneEvidencia es false con menos de 2 respuestas: entonces no se muestra el nivel.
	TieneEvidencia bool `json:"tiene_evidencia"`
}

// CambioDeCompetencia es el antes y el después de una competencia.
type CambioDeCompetencia struct {
	Antes   Competencia `json:"antes"`
	Despues Competencia `json:"despues"`
}

// --- Sesión ---

// IniciarSesion es el cuerpo de POST /api/sesiones.
type IniciarSesion struct {
	MisionID string `json:"mision_id"`
}

// EtapaDeDiagnostico indica que el alumno está en sus primeras misiones, que sirven para conocer su
// nivel (D-44). La interfaz lo muestra como «Conociendo tu nivel · misión 2 de 5»; nunca dice
// «examen» ni «evaluación».
type EtapaDeDiagnostico struct {
	// MisionActual es la misión del diagnóstico en la que va (misiones completadas + 1).
	MisionActual int `json:"mision_actual"`
	// Total es cuántas misiones dura el diagnóstico (DIAGNOSTICO_MISIONES).
	Total int `json:"total"`
}

// Sesion es el estado de una sesión de misión.
type Sesion struct {
	ID     string `json:"id"`
	Estado string `json:"estado"` // En curso, Finalizada, Abandonada
	Mision Mision `json:"mision"`
	// FeedbackAprendizaje es la política de corrección que se aplica: hoy siempre «Tras
	// confirmar» (corrección tras cada respuesta), sea cual sea el valor del Excel.
	FeedbackAprendizaje string         `json:"feedback_aprendizaje"`
	Paradas             []ParadaDeRuta `json:"paradas"`
	// ParadaActual es el orden de la siguiente parada por responder (0 si ya no queda ninguna).
	ParadaActual int       `json:"parada_actual"`
	Inicio       time.Time `json:"inicio"`
	// Diagnostico solo viene mientras el alumno está en la etapa de diagnóstico.
	Diagnostico *EtapaDeDiagnostico `json:"diagnostico,omitempty"`
	// TutorialPendiente es true si esta es la PRIMERA misión del alumno y aún no vio u omitió el
	// tutorial (D-46). Se marca como visto con POST /api/tutorial/completar.
	TutorialPendiente bool `json:"tutorial_pendiente"`
}

// Opcion es una alternativa ANTES de responder. No dice si es la correcta.
type Opcion struct {
	ID    string `json:"id"`
	Orden int    `json:"orden"`
	Texto string `json:"texto"`
}

// Dato es una pieza de información del paciente autorizada para esta parada.
type Dato struct {
	// Tipo: «Campo caso» (dato estable del paciente) o «Evento» (un hallazgo en el tiempo).
	Tipo string `json:"tipo"`
	// Grupo indica en qué pestaña mostrarlo: Historia, Exploración, Laboratorio, Imagen,
	// Diagnóstico, Tratamiento o Evolución.
	Grupo string `json:"grupo"`
	// Etiqueta es el nombre del dato: «Edad», «TSH», «Antecedentes».
	Etiqueta string `json:"etiqueta"`
	// Valor ya viene formateado con su unidad: «24 mUI/L», «68 años».
	Valor string `json:"valor"`
	// Referencia es el rango o criterio de referencia, tal cual: «0,4–4 mUI/L». Nunca dice
	// «alto» ni «bajo»: interpretar es trabajo del alumno.
	Referencia string `json:"referencia,omitempty"`
	// Detalle reúne vía, frecuencia y duración de un tratamiento.
	Detalle string `json:"detalle,omitempty"`
	// Funcion: Esencial o Complementario.
	Funcion string `json:"funcion"`
	Orden   int    `json:"orden"`
}

// Variante describe la versión de la pregunta que eligió el motor.
type Variante struct {
	Nombre          string `json:"nombre"` // Estándar, Guiada
	PideConfianza   bool   `json:"pide_confianza"`
	PermiteNoSe     bool   `json:"permite_no_se"`
	TiempoEstimadoS *int   `json:"tiempo_estimado_s,omitempty"`
}

// Eleccion explica por qué el motor eligió esta variante.
type Eleccion struct {
	Motivo string `json:"motivo"`
	// Probabilidad es la P de acierto estimada, en porcentaje.
	Probabilidad int `json:"probabilidad"`
	// HuboAlternativas es true si el motor eligió entre varias variantes.
	HuboAlternativas bool `json:"hubo_alternativas"`
}

// Parada es la respuesta de GET /api/sesiones/{id}/paradas/{orden}.
type Parada struct {
	SesionID string `json:"sesion_id"`
	Orden    int    `json:"orden"`
	// Total cuenta las paradas de caso y las de refuerzo que ya estén planificadas.
	Total int `json:"total"`
	// Tipo: «Caso» o «Refuerzo». En una parada de refuerzo (pregunta tipo examen) no hay paciente
	// ni datos: `paciente.alias` va vacío y `datos` es una lista vacía.
	Tipo string `json:"tipo"`
	// Origen solo viene en una parada de refuerzo: de dónde sale la pregunta («ENAM 2023» o «Práctica
	// basada en el caso de Hugo»). Va vacío si no hay dato (D-49).
	Origen string `json:"origen,omitempty"`
	// ExplicarRefuerzo es true en una parada de refuerzo si es la primera vez que el alumno ve una:
	// la interfaz explica qué es (D-50).
	ExplicarRefuerzo bool     `json:"explicar_refuerzo,omitempty"`
	Titulo           string   `json:"titulo"`
	Enunciado        string   `json:"enunciado"`
	Paciente         Paciente `json:"paciente"`
	Opciones         []Opcion `json:"opciones"`
	Datos            []Dato   `json:"datos"`
	Variante         Variante `json:"variante"`
	Eleccion         Eleccion `json:"eleccion"`
	// MostradaEn es cuándo el servidor mostró esta parada por primera vez.
	MostradaEn time.Time `json:"mostrada_en"`
	// Respondida es true si esta parada ya tiene una respuesta registrada.
	Respondida bool `json:"respondida"`
	// Correccion solo viene si la parada ya se respondió; antes de responder nunca.
	Correccion *Correccion `json:"correccion,omitempty"`
}

// EnviarIntento es el cuerpo de POST /api/sesiones/{id}/intentos.
type EnviarIntento struct {
	Orden int `json:"orden"`
	// TipoRespuesta: «Opción», «No sé» u «Omisión».
	TipoRespuesta string  `json:"tipo_respuesta"`
	OpcionID      *string `json:"opcion_id,omitempty"`
	// Confianza: «Poco», «Algo» o «Mucho». Opcional.
	Confianza       string `json:"confianza,omitempty"`
	CambioRespuesta bool   `json:"cambio_respuesta,omitempty"`
	TiempoInactivoS *int   `json:"tiempo_inactivo_s,omitempty"`
}

// OpcionResuelta es una alternativa DESPUÉS de responder.
type OpcionResuelta struct {
	ID          string `json:"id"`
	Orden       int    `json:"orden"`
	Texto       string `json:"texto"`
	EsCorrecta  bool   `json:"es_correcta"`
	Explicacion string `json:"explicacion"`
	// Elegida es true en la opción que marcó el alumno.
	Elegida bool `json:"elegida"`
	// ErrorProbable es la hipótesis de error del distractor elegido. Es una hipótesis, no un
	// diagnóstico del alumno; solo viene en la opción que eligió.
	ErrorProbable string `json:"error_probable,omitempty"`
}

// Perla es un mensaje breve y memorable. Solo sale tras responder (dentro de la corrección, cuando
// el alumno falló) o en el resultado de la misión.
type Perla struct {
	Codigo    string `json:"codigo"`
	Titulo    string `json:"titulo"`
	Contenido string `json:"contenido"`
	// SinValidar es true si el contenido no está validado (estado distinto de «Validado»): la
	// pantalla muestra «Contenido sin validación médica».
	SinValidar bool `json:"sin_validar"`
}

// Correccion es la retroalimentación de una parada ya respondida.
type Correccion struct {
	TipoRespuesta string `json:"tipo_respuesta"`
	// Resultado: Correcta, Incorrecta o No sé. Vacío en una omisión.
	Resultado string           `json:"resultado,omitempty"`
	Opciones  []OpcionResuelta `json:"opciones"`
	// Explicacion es el fundamento de la respuesta correcta.
	Explicacion string `json:"explicacion"`
	// ParaRecordar es el mensaje educativo general de la pregunta.
	ParaRecordar string `json:"para_recordar,omitempty"`
	Confianza    string `json:"confianza"`
	TiempoS      int    `json:"tiempo_s"`
	// Competencia es cómo cambió el nivel del alumno. No viene si no hubo evidencia.
	Competencia *CambioDeCompetencia `json:"competencia,omitempty"`
	// Perla viene solo si el alumno falló y el error probable de la opción que eligió tiene una perla
	// de uso automático «Tras error».
	Perla *Perla `json:"perla,omitempty"`
}

// Intento es la respuesta de POST /api/sesiones/{id}/intentos.
type Intento struct {
	Orden int `json:"orden"`
	// SesionFinalizada es true si era la última parada.
	SesionFinalizada bool `json:"sesion_finalizada"`
	// SiguienteOrden es la parada que sigue; no viene si la sesión terminó.
	SiguienteOrden *int `json:"siguiente_orden,omitempty"`
	// Correccion es la retroalimentación de la parada recién respondida. Viene siempre: el
	// feedback es inmediato en todas las misiones.
	Correccion *Correccion `json:"correccion,omitempty"`
}

// ParadaResuelta es una parada dentro del resultado de la sesión.
type ParadaResuelta struct {
	Orden int `json:"orden"`
	// Tipo: «Caso» o «Refuerzo».
	Tipo            string     `json:"tipo"`
	Titulo          string     `json:"titulo"`
	Enunciado       string     `json:"enunciado"`
	RespuestaTexto  string     `json:"respuesta_texto"`
	TiempoEstimadoS int        `json:"tiempo_estimado_s"`
	Correccion      Correccion `json:"correccion"`
}

// ResumenDeSesion son las cuentas de una sesión terminada.
type ResumenDeSesion struct {
	Total           int `json:"total"`
	Correctas       int `json:"correctas"`
	Incorrectas     int `json:"incorrectas"`
	NoSe            int `json:"no_se"`
	Omitidas        int `json:"omitidas"`
	TiempoTotalS    int `json:"tiempo_total_s"`
	TiempoEstimadoS int `json:"tiempo_estimado_s"`
}

// FeedbackDeSesion es la opinión del alumno: cuerpo de POST /api/sesiones/{id}/feedback y
// parte del resultado.
type FeedbackDeSesion struct {
	Calificacion int    `json:"calificacion"` // de 1 a 5
	Comentario   string `json:"comentario,omitempty"`
}

// Resultado es la respuesta de GET /api/sesiones/{id}/resultado.
type Resultado struct {
	SesionID     string                `json:"sesion_id"`
	Mision       Mision                `json:"mision"`
	Resumen      ResumenDeSesion       `json:"resumen"`
	Paradas      []ParadaResuelta      `json:"paradas"`
	Competencias []CambioDeCompetencia `json:"competencias"`
	// Perlas son las perlas «Fin de misión» de las preguntas de la misión, sin duplicados. Vacía si
	// no hay: entonces la pantalla no muestra la tarjeta.
	Perlas   []Perla           `json:"perlas"`
	Feedback *FeedbackDeSesion `json:"feedback,omitempty"`
}

// --- Recomendación ---

// SiguienteCaso es la respuesta de GET /api/siguiente-caso.
type SiguienteCaso struct {
	Mision Mision `json:"mision"`
	// Motivo, en una frase que sigue a «Te lo sugerimos porque…».
	Motivo string `json:"motivo"`
	// Regla del motor que la produjo: diagnostico, error_repetido o cercana_a_tu_nivel.
	Regla string `json:"regla"`
	// Diagnostico solo viene mientras el alumno está en la etapa de diagnóstico.
	Diagnostico *EtapaDeDiagnostico `json:"diagnostico,omitempty"`
	// Probabilidad de acierto estimada, en porcentaje.
	Probabilidad int `json:"probabilidad"`
	// Competencia a reforzar; solo con la regla error_repetido.
	Competencia string `json:"competencia,omitempty"`
}

// --- Progreso ---

// IntentoDeHistorial es una respuesta pasada del alumno.
type IntentoDeHistorial struct {
	SesionID string `json:"sesion_id"`
	// SesionFinalizada es true si la sesión de esta respuesta ya terminó (tiene resultado).
	SesionFinalizada bool   `json:"sesion_finalizada"`
	MisionTitulo     string `json:"mision_titulo"`
	Paciente         string `json:"paciente"`
	// PerfilPaciente repite el nombre con su edad y sexo (cuando están definidos): lo que
	// hace falta para escribir «Nombre, 68 años» y para dibujar el retrato del paciente.
	PerfilPaciente    Paciente  `json:"perfil_paciente"`
	Orden             int       `json:"orden"`
	Titulo            string    `json:"titulo"`
	CompetenciaCodigo string    `json:"competencia_codigo,omitempty"`
	TipoRespuesta     string    `json:"tipo_respuesta"`
	Resultado         string    `json:"resultado,omitempty"`
	Confianza         string    `json:"confianza"`
	TiempoS           int       `json:"tiempo_s"`
	RespondidoEn      time.Time `json:"respondido_en"`
	// NivelDespues es σ(θ) tras esta respuesta, en porcentaje. No viene si no hubo evidencia.
	NivelDespues  *int   `json:"nivel_despues,omitempty"`
	ErrorProbable string `json:"error_probable,omitempty"`
}

// ErrorRepetido agrupa las veces que el alumno eligió un mismo error probable.
type ErrorRepetido struct {
	Codigo string `json:"codigo"`
	Titulo string `json:"titulo"`
	Veces  int    `json:"veces"`
	// Casos son los pacientes en los que apareció, con su edad y sexo para dibujar el retrato.
	Casos []Paciente `json:"casos"`
	// ParaRecordar es el mensaje educativo de la última pregunta donde ocurrió.
	ParaRecordar string `json:"para_recordar,omitempty"`
}

// DecisionDelSistema es algo que el motor eligió por el alumno, con su porqué.
type DecisionDelSistema struct {
	Tipo         string    `json:"tipo"` // Siguiente misión o Variante
	Eleccion     string    `json:"eleccion"`
	Motivo       string    `json:"motivo"`
	Probabilidad *int      `json:"probabilidad,omitempty"`
	Fecha        time.Time `json:"fecha"`
}

// ConfianzaFrenteAAciertos cruza la seguridad declarada con el resultado.
type ConfianzaFrenteAAciertos struct {
	Nivel     string `json:"nivel"` // Poco, Algo, Mucho
	Total     int    `json:"total"`
	Correctas int    `json:"correctas"`
}

// AvanceDeTerritorio es cuántas misiones completó el alumno en un territorio.
type AvanceDeTerritorio struct {
	Territorio  Referencia `json:"territorio"`
	Mundo       string     `json:"mundo"`
	Completadas int        `json:"completadas"`
	Total       int        `json:"total"`
}

// ResumenDeProgreso son los indicadores generales del alumno.
type ResumenDeProgreso struct {
	Respuestas  int `json:"respuestas"`
	Correctas   int `json:"correctas"`
	Incorrectas int `json:"incorrectas"`
	NoSe        int `json:"no_se"`
	// TiempoMedioS es el tiempo medio por respuesta, en segundos.
	TiempoMedioS int `json:"tiempo_medio_s"`
	// TiempoEstimadoMedioS es el tiempo estimado medio de las variantes respondidas.
	TiempoEstimadoMedioS int `json:"tiempo_estimado_medio_s"`
	// MuySeguroYErro cuenta las veces que marcó «Mucho» y no acertó.
	MuySeguroYErro int `json:"muy_seguro_y_erro"`
}

// Progreso es la respuesta de GET /api/progreso.
type Progreso struct {
	Resumen      ResumenDeProgreso          `json:"resumen"`
	Avance       []AvanceDeTerritorio       `json:"avance"`
	Competencias []Competencia              `json:"competencias"`
	Historial    []IntentoDeHistorial       `json:"historial"`
	Confianza    []ConfianzaFrenteAAciertos `json:"confianza"`
	Errores      []ErrorRepetido            `json:"errores"`
	Decisiones   []DecisionDelSistema       `json:"decisiones"`
}

// --- Administración: importaciones ---

// Hallazgo es una línea del reporte del importador.
type Hallazgo struct {
	Severidad string `json:"severidad"` // BLOQUEA o AVISO
	Hoja      string `json:"hoja"`
	Fila      int    `json:"fila"`
	Columna   string `json:"columna"`
	Regla     string `json:"regla"`
	Clave     string `json:"clave"`
	Mensaje   string `json:"mensaje"`
}

// ConteoDeTabla dice qué pasó con las filas de una tabla.
type ConteoDeTabla struct {
	Tabla        string `json:"tabla"`
	Leidas       int    `json:"leidas"`
	Creadas      int    `json:"creadas"`
	Actualizadas int    `json:"actualizadas"`
	SinCambios   int    `json:"sin_cambios"`
	Omitidas     int    `json:"omitidas"`
}

// Importacion es una ejecución del importador.
type Importacion struct {
	ID       string    `json:"id"`
	Archivo  string    `json:"archivo"`
	Entorno  string    `json:"entorno"` // demo o prod
	Modo     string    `json:"modo"`    // validar o cargar
	Estado   string    `json:"estado"`  // Sin bloqueos, Con bloqueos, Cargada, Fallida
	Mensaje  string    `json:"mensaje"`
	Bloqueos int       `json:"bloqueos"`
	Avisos   int       `json:"avisos"`
	CreadoEn time.Time `json:"creado_en"`
	// Tablas y Hallazgos vienen completos al ejecutar; en el historial vienen vacíos para no
	// enviar miles de líneas.
	Tablas    []ConteoDeTabla `json:"tablas"`
	Hallazgos []Hallazgo      `json:"hallazgos"`
}

// Importaciones es la respuesta de GET /api/admin/importaciones.
type Importaciones struct {
	Importaciones []Importacion `json:"importaciones"`
}

// Salud es la respuesta de GET /api/salud.
type Salud struct {
	Estado  string `json:"estado"`
	Entorno string `json:"entorno"`
}
