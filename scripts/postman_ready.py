#!/usr/bin/env python3
"""Genera solicitudes concretas y permite responder sin copiar UUID a mano.

GET siempre consulta la pregunta persistida. El servidor calcula resultado y EXP.
La última pareja cuerpo/clave se conserva para un reintento explícito. No entrena
la LSTM ni obtiene claves de corrección antes de enviar una respuesta.
"""
import argparse
import json
import os
from pathlib import Path
import urllib.error
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
DEFAULT_ENV = ROOT / 'docs/postman/Odyss.live.postman_environment.json'


def write_json(path, value):
    # Reemplazo atómico: un proceso interrumpido no deja JSON escrito a medias.
    temporary = path.with_suffix(path.suffix + '.tmp')
    temporary.write_text(json.dumps(value, indent=2, ensure_ascii=False) + '\n')
    temporary.replace(path)


def call(base, token, method, path, body=None, key=None):
    headers = {'Authorization': 'Bearer ' + token, 'Content-Type': 'application/json'}
    if key:
        headers['Idempotency-Key'] = key
    request = urllib.request.Request(base.rstrip('/') + '/api/v1' + path, method=method, headers=headers, data=json.dumps(body).encode() if body is not None else None)
    try:
        with urllib.request.urlopen(request, timeout=30) as response:
            return json.load(response)
    except urllib.error.HTTPError as error:
        raise RuntimeError(f'HTTP {error.code}: {error.read().decode()}') from None


def answer_key(session, question, option):
    # Determinista por cuerpo: un reenvío conserva clave; otra alternativa la cambia.
    return f'ready-{session}-{question}-{option}'


def document(session, base, token, option):
    sid = session['id']
    q = session.get('current_question')
    urls = [
        ('Tu sesión y pregunta actual', f'{base}/api/v1/sessions/{sid}'),
        ('Pentágono', f"{base}/api/v1/students/{session['student_id']}/competencies?topic_id={session['topic_id']}"),
        ('Decisiones y pesos', f'{base}/api/v1/sessions/{sid}/decisions?limit=200&offset=0'),
        ('Resumen y EXP', f'{base}/api/v1/sessions/{sid}/summary'),
        ('Estado de la LSTM', f'{base}/api/v1/recommender'),
        ('Tu ruta', f"{base}/api/v1/routes/{session['route_id']}"),
    ]
    # Nunca incorporar credenciales personalizadas al documento del repositorio.
    auth = 'local-student-token' if token == 'local-student-token' else '{{student_token}}'
    parts = ['# Odyss: comandos listos para copiar y pegar',
             f"Sesión `{sid}` · **{session['answered']}/{session['total_questions']} respuestas** · estado `{session['status']}`.",
             'Este documento contiene una fotografía de la pregunta presentada. Después de responder, regenera el documento: el identificador de la pregunta cambia.',
             '## 1. Actualizar los comandos sin responder',
             'Desde la raíz del backend, copia al terminal:\n\n```bash\npython3 scripts/postman_ready.py show\n```',
             '## 2. Consultar la pregunta actual',
             f'En Postman selecciona **GET**, pega esta URL y configura Authorization → Bearer Token → `{auth}`:\n\n```text\n{urls[0][1]}\n```',
             f"El GET no avanza. La respuesta contiene `current_question.id`, `options`, `competency`, `difficulty` y `recommendation`. El cuerpo contiene el contexto desbloqueado; no envíes contexto ni notas para responder."]
    if q:
        allowed = [o['id'] for o in q['options']]
        body = {'question_id': q['id'], 'option_id': option}
        key = answer_key(sid, q['id'], option)
        url = f'{base}/api/v1/sessions/{sid}/answers'
        parts += ['## 3. Responder esta pregunta',
                  f"Pregunta: **{q['prompt']}**\n\nCompetencia: `{q['competency']}`. Dificultad: `{q['difficulty']}`. Alternativas disponibles: {', '.join(allowed)}. Este ejemplo envía `{option}`; no significa que sea la correcta.",
                  '\n'.join(f"- **{o['id']}**: {o['text']}" for o in q['options']),
                  f'**POST**, pega la URL:\n\n```text\n{url}\n```',
                  f'**Headers**, pega estas claves y valores:\n\n| Key | Value |\n| --- | --- |\n| Authorization | Bearer {auth} |\n| Content-Type | application/json |\n| Idempotency-Key | {key} |',
                  '**Body → raw → JSON**, pega:\n\n```json\n' + json.dumps(body, indent=2) + '\n```',
                  'O importa el siguiente bloque completo en **Import → Raw text** de Postman. También funciona en el terminal:',
                  f"```bash\ncurl --request POST '{url}' \\\n  --header 'Authorization: Bearer {auth}' \\\n  --header 'Content-Type: application/json' \\\n  --header 'Idempotency-Key: {key}' \\\n  --data-raw '{json.dumps(body, separators=(',', ':'))}'\n```",
                  'Si repites exactamente ese cURL, el resultado se reproduce sin otro intento ni EXP. Para elegir B y obtener un cuerpo/clave coherentes, regenera con `python3 scripts/postman_ready.py show --option B`.',
                  '## 4. Continuar sin copiar identificadores',
                  'Este comando del terminal consulta la pregunta actual, envía tu alternativa, muestra feedback y actualiza el entorno y este documento:\n\n```bash\npython3 scripts/postman_ready.py answer --option A\n```',
                  'Sustituye A por la alternativa que elijas. Cada ejecución exitosa responde una pregunta actual. Para reintentar el último envío del helper, usa:\n\n```bash\npython3 scripts/postman_ready.py retry\n```',
                  'La respuesta del POST contiene `correct`, `explanation`, `feedback`, `mastery_before`, `mastery_after`, `difficulty_before`, `difficulty_after`, `exp_gained` y `session`. La siguiente pregunta sale de `session.current_question`.']
    else:
        parts += ['## Sesión finalizada', 'Ya no existe una pregunta pendiente. Consulta el resumen; para crear otra sesión utiliza el recorrido completo enlazado al final.']
    parts += ['## 5. Consultas listas: todas son GET', 'Sin cuerpo. Usa el mismo Bearer Token.']
    for name, url in urls[1:]:
        parts += [f'### {name}', f'```text\n{url}\n```', f"```bash\ncurl --request GET '{url}' --header 'Authorization: Bearer {auth}'\n```"]
    parts += ['## Cómo interpretar lo que cambia',
              '- El pentágono muestra dominio calculado con respuestas observadas; `null` significa sin evidencia.\n- `recommendation.weights` muestra las probabilidades finales por competencia.\n- `recommendation.neural.baseline_weights` permite comparar con las reglas.\n- `predicted_success` es una predicción de acierto, no una nota.\n- Cada cinco respuestas nuevas de una competencia se evalúa ascenso o descenso.\n- Cada acierto suma 10 EXP y completar la sesión suma 20.\n- La red usa el historial para inferir; responder no vuelve a entrenarla.',
              '## Sincronizar con el workspace odyss',
              'La API key configurada en la conexión MCP del IDE no se convierte automáticamente en una variable de este proceso. Si esa conexión no está disponible para el chat, puedes sincronizar desde tu terminal con este bloque. La clave se solicita sin mostrarla y no se guarda en los archivos del proyecto:',
              "```bash\nread -rsp 'Postman API key: ' POSTMAN_API_KEY\nexport POSTMAN_API_KEY\npython3 scripts/sync_postman.py\nunset POSTMAN_API_KEY\n```",
              'El helper busca el workspace odyss y sincroniza las colecciones y los entornos administrados por Odyss. No envía respuestas al backend. La conexión remota solo se considera completada cuando el helper confirma los recursos creados o actualizados.',
              '[Recorrido completo para crear perfil, ruta y sesión](postman-queries-start-to-finish.md).']
    return '\n\n'.join(parts) + '\n'


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('action', choices=['show', 'answer', 'retry'], nargs='?', default='show')
    parser.add_argument('--option', default='A')
    parser.add_argument('--environment', type=Path, default=DEFAULT_ENV)
    parser.add_argument('--output', type=Path, default=ROOT / 'docs/postman-copy-paste.md')
    args = parser.parse_args()
    environment = json.loads(args.environment.read_text())
    values = {v['key']: v['value'] for v in environment['values']}
    base = values['learning_url'].rstrip('/')
    token = os.environ.get('ODYSS_STUDENT_TOKEN', values['student_token'])
    sid = values.get('session_id')
    if not sid:
        parser.error('Prepara la sesión con python3 scripts/prepare_live_session.py')
    state_path = args.environment.with_suffix('.answer-state.json')
    if args.action == 'retry':
        if not state_path.exists():
            parser.error('No hay envío previo del helper. Para un cURL anterior, reenvía ese mismo cURL.')
        state = json.loads(state_path.read_text())
        if state['session_id'] != sid:
            parser.error('El último envío corresponde a otra sesión')
        result = call(base, token, 'POST', f'/sessions/{sid}/answers', state['body'], state['key'])
    elif args.action == 'answer':
        session = call(base, token, 'GET', f'/sessions/{sid}')
        q = session.get('current_question')
        if not q:
            parser.error('La sesión terminó; consulta su resumen')
        if args.option not in [o['id'] for o in q['options']]:
            parser.error('La alternativa no está entre las opciones de la pregunta actual')
        body = {'question_id': q['id'], 'option_id': args.option}
        state = {'session_id': sid, 'body': body, 'key': answer_key(sid, q['id'], args.option)}
        write_json(state_path, state)  # Antes del envío: recuperable si se pierde la respuesta.
        result = call(base, token, 'POST', f'/sessions/{sid}/answers', body, state['key'])
    else:
        result = None
    session = call(base, token, 'GET', f'/sessions/{sid}')
    q = session.get('current_question')
    if q and args.action == 'show' and args.option not in [o['id'] for o in q['options']]:
        parser.error('La alternativa no está entre las opciones de la pregunta actual')
    values.update(question_id=q['id'] if q else '', last_session_json=json.dumps(session, ensure_ascii=False))
    if result:
        values.update(last_answer_body=json.dumps(state['body']), last_idempotency_key=state['key'])
    environment['values'] = [{'key': k, 'value': v, 'enabled': True, 'type': 'default'} for k, v in values.items()]
    write_json(args.environment, environment)
    args.output.write_text(document(session, base, token, args.option))
    report = {'session_id': sid, 'answered': session['answered'], 'total': session['total_questions'], 'status': session['status'], 'question_id': q['id'] if q else None, 'document': str(args.output)}
    if result:
        report['response'] = {k: result[k] for k in ['correct', 'feedback', 'explanation', 'mastery_before', 'mastery_after', 'difficulty_before', 'difficulty_after', 'exp_gained']}
    print(json.dumps(report, indent=2, ensure_ascii=False))

if __name__ == '__main__':
    try:
        main()
    except (RuntimeError, urllib.error.URLError) as error:
        raise SystemExit(str(error)) from None
