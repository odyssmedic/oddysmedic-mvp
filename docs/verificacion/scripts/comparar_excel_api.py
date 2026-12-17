"""Compara lo que muestra la API con lo que dice docs/banco.xlsx (secciones B y C del reporte T1).

Uso (con la API levantada y el banco ya cargado):

    python -I docs/verificacion/scripts/comparar_excel_api.py [URL_API] [RUTA_XLSX]

Por defecto: http://localhost:8088 y docs/banco.xlsx. Termina con código 1 si algo no coincide.

Qué compara, para las 34 misiones:
  - título público, nivel de progresión, número de paradas y alias del paciente (hojas MISIONES,
    MISION_PREGUNTAS y CASOS_MAESTROS);
  - de cada misión, la parada 1: enunciado y texto de las opciones EN SU ORDEN (hojas PREGUNTAS y
    OPCIONES);
  - la política de corrección (feedback_aprendizaje).
Crea un alumno anónimo y abre una sesión por misión (no responde nada, así no mueve al motor).
"""
import json
import os
import sys
import urllib.request

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from leer_excel import hojas  # noqa: E402

API = sys.argv[1] if len(sys.argv) > 1 else "http://localhost:8088"
RUTA = sys.argv[2] if len(sys.argv) > 2 else os.path.join(os.path.dirname(__file__), "..", "..", "banco.xlsx")


def pedir(metodo, ruta, cuerpo=None, estudiante=None):
    datos = json.dumps(cuerpo).encode() if cuerpo is not None else None
    peticion = urllib.request.Request(API + ruta, data=datos, method=metodo)
    peticion.add_header("Content-Type", "application/json")
    if estudiante:
        peticion.add_header("X-Estudiante-Id", estudiante)
    with urllib.request.urlopen(peticion) as respuesta:
        return json.loads(respuesta.read().decode())


def tabla(libro, nombre):
    """Lista de diccionarios {encabezado: valor} de una hoja, sin las filas vacías."""
    filas = libro[nombre]
    encabezados = filas[0]
    resultado = []
    for fila in filas[1:]:
        fila = fila + [""] * (len(encabezados) - len(fila))
        if any(c.strip() for c in fila[:1]):
            resultado.append(dict(zip(encabezados, fila)))
    return resultado


def main():
    libro = hojas(RUTA)
    misiones = tabla(libro, "MISIONES")
    puestos = tabla(libro, "MISION_PREGUNTAS")
    casos = {c["caso_rev"]: c for c in tabla(libro, "CASOS_MAESTROS")}
    preguntas = {p["pregunta_rev"]: p for p in tabla(libro, "PREGUNTAS")}
    opciones = {}
    for o in tabla(libro, "OPCIONES"):
        opciones.setdefault(o["pregunta_rev"], []).append(o)

    estudiante = pedir("POST", "/api/estudiantes")["id"]
    en_api = pedir("GET", "/api/territorios/TER-ENDO/misiones", estudiante=estudiante)["misiones"]
    por_codigo = {m["codigo"]: m for m in en_api}

    errores, comprobaciones = [], 0

    def comprobar(condicion, mensaje):
        nonlocal comprobaciones
        comprobaciones += 1
        if not condicion:
            errores.append(mensaje)

    comprobar(len(misiones) == len(en_api) == 34, f"misiones: Excel {len(misiones)}, API {len(en_api)} (se esperaban 34)")
    for m in misiones:
        codigo = m["id_mision"] if m["id_mision"] else m["mision_rev"].rsplit("-v", 1)[0]
        api = por_codigo.get(codigo)
        comprobar(api is not None, f"{codigo}: no está en la API")
        if api is None:
            continue
        propios = sorted((p for p in puestos if p["mision_rev"] == m["mision_rev"]), key=lambda p: int(float(p["puesto"])))
        paradas = sorted({int(float(p["puesto"])) for p in propios})
        comprobar(api["titulo_publico"] == m["titulo_publico"], f"{codigo}: título «{api['titulo_publico']}» ≠ Excel «{m['titulo_publico']}»")
        comprobar(api["nivel_progresion"] == int(float(m["nivel_progresion"])), f"{codigo}: nivel de progresión distinto")
        comprobar(api["paradas"] == len(paradas), f"{codigo}: {api['paradas']} paradas en la API y {len(paradas)} en el Excel")
        alias = casos[m["caso_rev"]]["alias_paciente"]
        comprobar(api["paciente"]["alias"] == alias, f"{codigo}: paciente «{api['paciente']['alias']}» ≠ Excel «{alias}»")

        sesion = pedir("POST", "/api/sesiones", {"mision_id": api["id"]}, estudiante)
        comprobar(sesion["feedback_aprendizaje"] == m["feedback_aprendizaje"],
                  f"{codigo}: feedback «{sesion['feedback_aprendizaje']}» ≠ Excel «{m['feedback_aprendizaje']}»")
        parada = pedir("GET", f"/api/sesiones/{sesion['id']}/paradas/1", estudiante=estudiante)
        pregunta = preguntas[propios[0]["pregunta_rev"]]
        comprobar(parada["enunciado"] == pregunta["enunciado"], f"{codigo}: enunciado de la parada 1 distinto del Excel")
        esperadas = [o["texto"] for o in sorted(opciones[pregunta["pregunta_rev"]], key=lambda o: int(float(o["orden"])))]
        recibidas = [o["texto"] for o in sorted(parada["opciones"], key=lambda o: o["orden"])]
        comprobar(recibidas == esperadas, f"{codigo}: opciones de la parada 1 distintas del Excel")

    print(f"{comprobaciones} comprobaciones sobre {len(misiones)} misiones del Excel contra {API}")
    for e in errores:
        print("  ✗", e)
    print("RESULTADO:", "TODO COINCIDE" if not errores else f"{len(errores)} diferencias")
    sys.exit(1 if errores else 0)


main()
