#!/usr/bin/env python3
"""Genera la colección interactiva con documentación dentro de Postman.

No ejecuta respuestas ni publica recursos externos. Los archivos generados
pueden importarse o sincronizarse mediante el MCP/API de Postman.
"""
import json
from pathlib import Path
ROOT = Path(__file__).resolve().parents[1]
DOCS = ROOT / "docs/postman"


def event(kind, code):
    return {"listen": kind, "script": {"type": "text/javascript", "exec": code.splitlines()}}


def request(name, method, path, description, body=None, after="", before="", admin=False, headers=None):
    value = {"name": name, "request": {"method": method, "url": "{{learning_url}}" + path, "description": description, "header": [{"key": "Authorization", "value": "Bearer {{admin_token}}" if admin else "Bearer {{student_token}}"}] + (headers or [])}, "event": []}
    if body is not None:
        value["request"]["header"].append({"key": "Content-Type", "value": "application/json"})
        value["request"]["body"] = {"mode": "raw", "raw": body if isinstance(body, str) else json.dumps(body, indent=2, ensure_ascii=False), "options": {"raw": {"language": "json"}}}
    if before:
        value["event"].append(event("prerequest", before))
    if after:
        value["event"].append(event("test", after))
    return value


def main():
    visualization = (DOCS / "visualizer.js").read_text()
    store = """pm.test('HTTP correcto',()=>pm.expect(pm.response.code).to.be.oneOf([200,201]));
if(pm.response.code===200||pm.response.code===201){
const payload=pm.response.json();const s=payload.session||payload;
pm.environment.set('session_id',s.id);pm.environment.set('route_id',s.route_id);
pm.environment.set('last_session_json',JSON.stringify(s));
pm.environment.set('question_id',s.current_question?s.current_question.id:'');
pm.environment.set('current_prompt',s.current_question?s.current_question.prompt:'');
}
"""
    view = store + "\nif(pm.response.code===200||pm.response.code===201){\n" + visualization + "\n}"
    recover = """pm.test('HTTP 200',()=>pm.response.to.have.status(200));
if(pm.response.code===200){const items=pm.response.json().items;if(items.length){pm.environment.set('session_id',items[0].id);pm.environment.set('route_id',items[0].route_id);}else{console.log('No hay sesión activa. Usa Preparar ruta → Crear ruta → Iniciar sesión.');}}
"""
    prepare_answer = r"""const raw=pm.variables.replaceIn(pm.request.body.raw);
const body=JSON.parse(raw);
if(!body.question_id)throw new Error('Consulta primero tu sesión para obtener question_id.');
const mode=pm.environment.get('answer_mode')||'manual';
if(mode!=='manual'){
 const s=JSON.parse(pm.environment.get('last_session_json')||'{}');
 const q=s.current_question||{};const match=(q.prompt||'').match(/seleccione ([ABC])\./);
 if(!match)throw new Error('Los modos automáticos solo se permiten en fixtures que indican la alternativa de control.');
 const correct=match[1];const wrong=correct==='A'?'B':'A';
 if(mode==='correct')body.option_id=correct;
 else if(mode==='wrong')body.option_id=wrong;
 else if(mode==='fail_treatment')body.option_id=q.competency==='treatment_dosing'?wrong:correct;
 else throw new Error('answer_mode: manual, correct, wrong o fail_treatment');
}
const signature=JSON.stringify(body);
if(pm.environment.get('pending_answer_body')!==signature||!pm.environment.get('pending_idempotency_key')){
 pm.environment.set('pending_idempotency_key',pm.variables.replaceIn('{{$guid}}'));
 pm.environment.set('pending_answer_body',signature);
}
pm.request.body.update(signature);
pm.request.headers.upsert({key:'Idempotency-Key',value:pm.environment.get('pending_idempotency_key')});
"""
    after_answer = """if(pm.response.code===200){pm.environment.set('last_answer_body',pm.environment.get('pending_answer_body'));pm.environment.set('last_idempotency_key',pm.environment.get('pending_idempotency_key'));}
""" + view
    session_items = [
        request("01 Recuperar mi sesión activa", "GET", "/api/v1/students/{{student_id}}/sessions?status=active", "Busca la sesión persistida en PostgreSQL y guarda session_id/route_id. Útil al reabrir Postman o después de reiniciar el backend. No responde ni consume preguntas. Si está vacía, usa la carpeta Preparar ruta.", after=recover),
        request("02 Consultar mi sesión", "GET", "/api/v1/sessions/{{session_id}}", "Devuelve la pregunta presentada, contexto desbloqueado, progreso, EXP, pentágono y recomendación. El script guarda automáticamente question_id y last_session_json. Abre la pestaña **Visualize** para ver la interacción. Repetir GET no cambia la ruta.", after=view),
        request("03 Enviar mi respuesta", "POST", "/api/v1/sessions/{{session_id}}/answers", "Cambia option_id (A/B/C) en el entorno o el cuerpo y pulsa **Send**. Cada envío responde exactamente una pregunta. El servidor corrige, actualiza dominio/dificultad, suma EXP y persiste la pregunta siguiente; el script actualiza question_id automáticamente.\n\n**answer_mode**: manual (por defecto), correct, wrong o fail_treatment. Los últimos tres usan únicamente fixtures de software. fail_treatment permite observar refuerzo de tratamiento sin fallar las otras competencias.\n\n**Idempotencia**: la misma pareja pregunta/alternativa conserva la clave al reintentar; una pregunta nueva obtiene una clave nueva. Para reintentar el envío anterior tras avanzar usa la solicitud 07.\n\n**Neuronal**: recommendation.neural separa predicción y notas; muestra origen de entrenamiento, versión, pesos de las reglas, pesos finales, cambios de selección y señales de memoria. El modelo demo está entrenado con datos sintéticos.\n\nAbre **Visualize** tras responder. Un fallo no garantiza que la siguiente pregunta sea de la misma competencia: se respetan probabilidades, diversidad y dependencias.", body='{"question_id":"{{question_id}}","option_id":"{{option_id}}"}', before=prepare_answer, after=after_answer),
        request("04 Ver mi pentágono", "GET", "/api/v1/students/{{student_id}}/competencies?topic_id={{topic_id}}", "Cinco ejes de dominio observado por tema. value=null significa sin evidencia; menos de cinco respuestas produce insufficient_evidence. No confundir este valor con predicted_success de la LSTM. Visualize muestra el pentágono y el estado de la sesión consultada.", after="pm.test('HTTP 200',()=>pm.response.to.have.status(200));\nif(pm.response.code===200){\n"+visualization+"\n}"),
        request("05 Ver decisiones y pesos", "GET", "/api/v1/sessions/{{session_id}}/decisions?limit=200&offset=0", "Auditoría de cada elección: ordinal, algoritmo, motivo, pesos, limitaciones y evidencia neuronal. Compara neural.baseline_question_id con question_id: changed_selection informa si el modelo cambió la elección frente a las reglas con la misma semilla. El endpoint no ejecuta inferencia nueva. Visualize agrega una tabla histórica.", after="pm.test('HTTP 200',()=>pm.response.to.have.status(200));\nif(pm.response.code===200){\n"+visualization+"\n}"),
        request("06 Ver resumen y EXP", "GET", "/api/v1/sessions/{{session_id}}/summary", "Muestra aciertos, errores, competencias trabajadas, EXP y perlas de casos cuyas cuotas se completaron. También funciona mientras la sesión esté activa. Cada acierto añade 10 EXP; completar la sesión añade 20. Los reintentos no duplican puntos.", after="pm.test('HTTP 200',()=>pm.response.to.have.status(200));"),
        request("07 Reenviar último intento", "POST", "/api/v1/sessions/{{session_id}}/answers", "Reenvía exactamente last_answer_body con last_idempotency_key. Debe devolver el resultado anterior sin añadir intento ni EXP. Esta solicitud no reemplaza las variables de la pregunta actual, porque el resultado reproducido puede corresponder a un estado pasado; consulta 02 para recuperar el estado vigente.", body="{{last_answer_body}}", headers=[{"key":"Idempotency-Key","value":"{{last_idempotency_key}}"}], before="if(!pm.environment.get('last_answer_body')||!pm.environment.get('last_idempotency_key'))throw new Error('Primero envía una respuesta con la solicitud 03.');", after="pm.test('Reintento HTTP 200',()=>pm.response.to.have.status(200));"),
    ]
    start = [
        request("Estado del recomendador", "GET", "/api/v1/recommender", "Muestra modo por defecto, aporte neuronal, disponibilidad del modelo, origen de entrenamiento, particiones de alumnos y métricas. Si el servicio LSTM cae, las respuestas siguen usando reglas. Las métricas sintéticas demuestran funcionamiento técnico, no eficacia educativa validada.", after="pm.test('HTTP 200',()=>pm.response.to.have.status(200));"),
        request("Crear mi ruta", "POST", "/api/v1/routes", "Crear cuando quieras otra ruta. No borra historial. custom requiere initial_difficulty; from_zero usa basic. La etapa/año se registran en el estudiante. Guarda route_id. No iniciar otra sesión mientras exista una activa para el mismo estudiante.", body={"name":"Mi ruta viva con LSTM", "mode":"custom", "initial_difficulty":"intermediate", "discipline_id":"{{discipline_id}}", "specialty_id":"{{specialty_id}}", "topic_id":"{{topic_id}}"}, after="pm.test('HTTP 201',()=>pm.response.to.have.status(201));if(pm.response.code===201)pm.environment.set('route_id',pm.response.json().id);"),
        request("Iniciar sesión", "POST", "/api/v1/routes/{{route_id}}/sessions", "Usa case_count y questions_per_case del entorno: preguntas **por caso**. recommendation_mode permite rules o hybrid_lstm. Una sesión guarda su modo y fija la versión neuronal al recibir una predicción válida; cambiar el modelo no altera silenciosamente sesiones anteriores. Devuelve 422 si el banco no puede cumplir la cuota, o 409 si ya hay una sesión activa. La sesión creada permanece abierta para responder manualmente.", body='{"case_count":{{case_count}},"questions_per_case":{{questions_per_case}},"recommendation_mode":"{{recommendation_mode}}"}', after=view),
    ]
    training = [request("Exportar historial para entrenamiento", "GET", "/api/v1/admin/training-data", "Solo administrador. Exporta secuencias por alumno/tema sin nombres, textos clínicos ni claves. Los UUID se seudonimizan; sigue siendo información educativa que debe gestionarse como tal. source distingue fixture_attempts y real_attempts. Guarda la respuesta como dataset.json y entrena offline con python -m neural.train --dataset ... . Se exige un mínimo de diez alumnos para separar entrenamiento/validación/prueba. No se entrena dentro del POST de una respuesta.", admin=True, after="pm.test('HTTP 200',()=>pm.response.to.have.status(200));")]
    collection = {"info":{"name":"Odyss — sesión viva y LSTM", "schema":"https://schema.getpostman.com/json/collection/v2.1.0/collection.json", "description":"# Sesión viva en el workspace odyss\n\nSelecciona el entorno **odyss — sesión viva** y envía 01 Recuperar mi sesión activa → 02 Consultar mi sesión → 03 Enviar mi respuesta repetidamente. Abre **Visualize** para ver pentágono, pesos y LSTM. La sesión y el progreso viven en PostgreSQL; las variables de Postman solo mantienen identificadores para que no tengas que copiarlos.\n\nEsta colección es interactiva y no contiene bucles que consuman toda tu sesión. La colección Odyss — recorrido automatizado sirve para regresión y sí completa sus sesiones.\n\nLos casos publicados de demostración son fixtures de software. El modelo inicial es synthetic_demo, entrenado offline; predicted_success no sustituye el dominio observado ni implica validación educativa.\n\nLas carpetas incluyen documentación sobre parámetros, respuestas, idempotencia, entrenamiento y recuperación."}, "item":[{"name":"Sesión en vivo","description":"Enviar manualmente, una pregunta por Send. La sesión se actualiza al guardar cada respuesta.","item":session_items},{"name":"Preparar ruta","item":start},{"name":"Entrenamiento offline","item":training}]}
    collection_path = DOCS / "Odyss.live.postman_collection.json"
    # Los ejemplos guardados pertenecen a documentación, no a scripts regenerados.
    if collection_path.exists():
        old_collection = json.loads(collection_path.read_text())
        examples = {item["name"]: item.get("response", []) for folder in old_collection.get("item", []) for item in folder.get("item", [])}
        for folder in collection["item"]:
            for item in folder["item"]:
                if examples.get(item["name"]):
                    item["response"] = examples[item["name"]]
    collection_path.write_text(json.dumps(collection, indent=2, ensure_ascii=False) + "\n")
    previous=DOCS/"Odyss.live.postman_environment.json"
    old={v['key']:v['value'] for v in json.loads(previous.read_text()).get('values',[])} if previous.exists() else {}
    values={"learning_url":"http://localhost:8082","content_url":"http://localhost:8081","student_token":"local-student-token","admin_token":"local-admin-token","student_id":"00000000-0000-4000-8000-000000000001","discipline_id":"10000000-0000-4000-8000-000000000001","specialty_id":"10000000-0000-4000-8000-000000000002","topic_id":"10000000-0000-4000-8000-000000000003","route_id":"","session_id":"","question_id":"","option_id":"A","answer_mode":"manual","case_count":"2","questions_per_case":"15","recommendation_mode":"hybrid_lstm","last_session_json":"{}","last_answer_body":"","last_idempotency_key":""}
    values.update(old)
    env={"name":"odyss — sesión viva","values":[{"key":k,"value":v,"enabled":True,"type":"default"} for k,v in values.items()],"_postman_variable_scope":"environment"}
    previous.write_text(json.dumps(env,indent=2,ensure_ascii=False)+"\n")

if __name__=="__main__":main()
