#!/usr/bin/env python3
"""Actualiza el contrato neuronal y las descripciones de las colecciones."""
import json
import re
from pathlib import Path
ROOT = Path(__file__).resolve().parents[1]
PATH = ROOT / 'docs/openapi.json'
string={'type':'string'};integer={'type':'integer'};number={'type':'number'};uuid={'type':'string','format':'uuid'}
def ref(name):return {'$ref':'#/components/schemas/'+name}
def array(value):return {'type':'array','items':value}
def obj(props,required=()):
    result={'type':'object','properties':props,'additionalProperties':False}
    if required:result['required']=list(required)
    return result

def update_journey(api):
    s=api['components']['schemas'];p=api['paths']
    st={'type':'string'};uid={'type':'string','format':'uuid'};num={'type':'integer','minimum':0}
    def ref(n):return {'$ref':'#/components/schemas/'+n}
    def arr(t):return {'type':'array','items':t}
    def obj(props,required=()):return {'type':'object','properties':props,**({'required':list(required)} if required else {})}
    prefs={'university':{'type':'string','maxLength':200},'career':{'type':'string','maxLength':200},'training_goal':{'type':'string','maxLength':1000},'entry_mode':{'type':'string','enum':['explore','diagnostic']},'discipline_id':uid,'specialty_ids':arr(uid)}
    s['AccountRegister']['properties'].update(prefs)
    for name in ['Student','AccountRegister']:
        s[name]['properties']['stage']['enum']=['student','fourth_year','extern','intern','general_practitioner','resident']
    s['JourneyPreferences']=obj(prefs)
    s['Enrollment']=obj({'discipline_id':uid,'specialty_ids':arr(uid)},['discipline_id','specialty_ids'])
    s['ObservedAxis']=obj({'competency':st,'answers':num,'correct':num,'value':{'type':'number','nullable':True},'evidence':st,'difficulty':st,'recommend_reforcement':{'type':'boolean'}})
    s['Session']['properties']['session_metrics']=arr(ref('ObservedAxis'))
    s['Summary']['properties'].update({'competencies':arr(ref('ObservedAxis')),'historical_competencies':arr(ref('Axis')) if 'Axis' in s else {'type':'array','items':{'type':'object'}},'case_results':arr(obj({'case_id':uid,'title':st,'answers':num,'competencies':arr(ref('ObservedAxis'))}))})
    s['PlanRequest']=obj({'kind':{'type':'string','enum':['practice','diagnostic']},'route_id':uid,'discipline_id':uid,'specialty_ids':arr(uid),'case_count':{'type':'integer','minimum':1,'maximum':20},'question_mode':{'type':'string','enum':['all','total','per_case','quotas']},'questions':{'type':'integer','minimum':1,'maximum':100},'priorities':arr(st),'quotas':{'type':'object','additionalProperties':{'type':'integer','minimum':0,'maximum':100}}})
    counts={'type':'object','additionalProperties':num}
    s['SessionProposal']=obj({'id':uid,'kind':st,'case_count':num,'requested_questions':num,'additional_questions':num,'total_questions':num,'coverage':counts,'missing':counts})
    def add(path,method,summary,result,body=None,status=200):
        op={'summary':summary,'tags':['journey'],'security':[{'cookieAuth':[]}],'servers':[{'url':'http://localhost:8082'}],'responses':{str(status):{'description':'Resultado correcto','content':{'application/json':{'schema':result}}} if status!=204 else {'description':'Inscripción guardada'}}}
        for code in [400,401,403,404,409,422,503]:op['responses'][str(code)]={'description':'Error de validación, disponibilidad, sesión activa o propiedad','content':{'application/json':{'schema':ref('Error')}}}
        if body:op['requestBody']={'required':True,'content':{'application/json':{'schema':body}}}
        if '{id}' in path:op.setdefault('parameters',[]).append({'name':'id','in':'path','required':True,'schema':uid})
        if method=='post':
            op.setdefault('parameters',[]).extend([{'name':'X-CSRF-Token','in':'header','required':True,'schema':st},{'name':'Origin','in':'header','required':True,'schema':st}])
        p.setdefault(path,{})[method]=op
        return op
    add('/api/v1/me/preferences','get','Perfil académico y mundos inscritos',obj({'profile':ref('JourneyPreferences'),'enrollments':arr(ref('Enrollment')),'data_origin':st}))
    add('/api/v1/me/enrollments','post','Inscribirse o actualizar especialidades de un mundo',{},ref('Enrollment'),204)
    op=add('/api/v1/session-proposals','post','Calcular propuesta de práctica o diagnóstico',ref('SessionProposal'),ref('PlanRequest'),201)
    op['description']='La práctica requiere route_id y cantidades; diagnóstico requiere disciplina y especialidades y busca dos preguntas por competencia. La propuesta congela preguntas y pacientes sin exponerlos. Expira en 30 minutos. Las cuotas y el total pueden requerir preguntas adicionales por dependencias; el diagnóstico informa cobertura parcial.'
    op=add('/api/v1/session-proposals/{id}/start','post','Confirmar propuesta y crear sesión',ref('Session'),status=201)
    op['responses']['200']=op['responses']['201'];op['description']='Repetir la confirmación devuelve la sesión existente; no crea otra. Solo el propietario puede confirmar y solo puede existir una sesión activa.'
    op=add('/api/v1/me/progress','get','Aciertos y respuestas acumulados por competencia',obj({'axes':arr(ref('ObservedAxis')),'answers':num,'note':st}))
    op['parameters']=[{'name':key,'in':'query','schema':uid} for key in ['discipline_id','specialty_id','topic_id']]
    import copy
    for kind in ['disciplines','specialties']:
        p['/api/v1/public/'+kind]=copy.deepcopy(p['/api/v1/'+kind]);p['/api/v1/public/'+kind]['get']['security']=[]
    api['info']['version']='1.2.0'

def main():
    api=json.loads(PATH.read_text());schemas=api['components']['schemas'];paths=api['paths']
    schemas['NeuralEvidence']=obj({'status':{'type':'string','enum':['used','cold_start','fallback']},'model_version':string,'training_source':string,'blend':number,'history_length':integer,'predicted_success':{'type':'object','additionalProperties':number},'probabilities':{'type':'object','additionalProperties':{'type':'object','additionalProperties':number}},'baseline_weights':{'type':'object','additionalProperties':number},'baseline_question_id':uuid,'changed_selection':{'type':'boolean'},'trace':{'type':'object','additionalProperties':number},'message':string})
    schemas['Recommendation']['properties']['neural']={'allOf':[ref('NeuralEvidence')],'nullable':True}
    schemas['Session']['properties']['recommendation_mode']={'type':'string','enum':['rules','hybrid_lstm']}
    body=paths['/api/v1/routes/{id}/sessions']['post']['requestBody']['content']['application/json']['schema']
    body['properties']['recommendation_mode']={'type':'string','enum':['rules','hybrid_lstm'],'description':'Modo persistido en esta sesión; por defecto se usa la configuración del servicio.'}
    pagination=[{'name':'limit','in':'query','schema':{'type':'integer','minimum':1,'maximum':200,'default':50}},{'name':'offset','in':'query','schema':{'type':'integer','minimum':0,'default':0}}]
    def add(path,summary,result,params=None,description=''):
        op={'summary':summary,'description':description,'tags':['learning'],'security':[{'LocalBearer':[]}],'servers':[{'url':'http://localhost:8082'}],'responses':{'200':{'description':'Resultado correcto','content':{'application/json':{'schema':result}}}}}
        for status in ['400','401','403','404','422']:op['responses'][status]={'description':'Solicitud inválida, acceso no permitido o export demasiado grande','content':{'application/json':{'schema':ref('Error')}}}
        parameters=params or []
        if '{id}' in path:parameters=[{'name':'id','in':'path','required':True,'schema':uuid}]+parameters
        if parameters:op['parameters']=parameters
        paths[path]={'get':op}
    # Metadata extensible: cada versión de entrenamiento puede agregar métricas.
    add('/api/v1/recommender','Estado y metadatos del recomendador',obj({'default_mode':string,'neural_weight':number,'rules_version':string,'model_available':{'type':'boolean'},'model':{'type':'object','nullable':True,'additionalProperties':True},'message':string}),description='El modelo demo es synthetic_demo. Las predicciones no sustituyen el dominio observado. Si el modelo no está disponible, las sesiones usan reglas como fallback.')
    item=obj({'id':uuid,'route_id':uuid,'topic_id':uuid,'status':string,'answered':integer,'total_questions':integer,'exp':integer,'created_at':{'type':'string','format':'date-time'}})
    add('/api/v1/students/{id}/sessions','Recuperar sesiones del estudiante',obj({'items':array(item),'limit':integer,'offset':integer}),pagination+[{'name':'status','in':'query','schema':{'type':'string','enum':['active','completed','cancelled']}}])
    decision=obj({'ordinal':integer,'question_id':uuid,'algorithm':string,'weights':{'type':'object','additionalProperties':number},'reason':string,'limitations':array(string),'neural':{'allOf':[ref('NeuralEvidence')],'nullable':True}})
    add('/api/v1/sessions/{id}/decisions','Auditoría de decisiones y señal neuronal',obj({'session_id':uuid,'recommendation_mode':string,'total':integer,'items':array(decision),'limit':integer,'offset':integer}),pagination,description='Vista persistida: no ejecuta una inferencia nueva ni expone claves o preguntas futuras.')
    event=obj({'competency':string,'difficulty':string,'correct':{'type':'boolean'},'duration_ms':integer,'demo':{'type':'boolean'}})
    sequence=obj({'learner_key':string,'topic_key':string,'events':array(event)})
    add('/api/v1/admin/training-data','Exportar historial seudonimizado para entrenamiento',obj({'schema_version':string,'source':string,'event_count':integer,'fixture_event_count':integer,'sequences':array(sequence)}),description='Solo administrador. Máximo 100000 eventos por export. Sin nombres, textos clínicos, alternativas ni claves. source distingue respuestas a fixtures de datos reales. Un modelo requiere particiones por alumno para evitar fuga de datos.')
    api['info']['version']='1.1.0'
    api['info']['description']='Demo local con Go y LSTM Python. Contenido :8081; Aprendizaje :8082; inferencia interna :8083. El modo hybrid_lstm combina predicción neuronal y reglas con fallback. Tokens de desarrollo ligados a estudiantes fijos.'
    update_journey(api)
    PATH.write_text(json.dumps(api,indent=2,ensure_ascii=False)+'\n')
    for name in ['Odyss.postman_collection.json','Odyss.admin.postman_collection.json']:
        file=ROOT/'docs/postman'/name;collection=json.loads(file.read_text())
        collection['info']['description']=(collection['info'].get('description','').split('\n\n## Contrato documentado')[0]+'\n\n## Contrato documentado\nCada solicitud describe método, argumentos, autenticación y códigos de respuesta. Para interacción manual con pentágono y LSTM usa Odyss — sesión viva y LSTM; este recorrido automatizado completa sus sesiones. El backend guarda el progreso y el modo de recomendación. El modelo inicial está entrenado con datos sintéticos.')
        def visit(items):
            for item in items:
                if 'item' in item:visit(item['item']);continue
                request=item.get('request',{});url=request.get('url','');url=url.get('raw','') if isinstance(url,dict) else url
                path=re.sub(r'^\{\{[^}]+\}\}','',url).split('?')[0]
                path=re.sub(r'\{\{[^}]+\}\}','{id}',path)
                op=paths.get(path,{}).get(request.get('method','').lower())
                if not op:continue
                custom=request.get('description','').split('\n\n### Contrato')[0]
                doc='### Contrato\n'+op['summary']+'\n\n**Método:** `'+request['method']+' '+path+'`.\n\n**Autenticación:** Bearer; tokens locales en el entorno. Recursos personales validan propiedad; `/admin` exige administrador.\n\n**Respuestas:** '+', '.join('`'+code+'`' for code in op['responses'])+'. Los errores incluyen `error.code`, `error.message`, `error.details` y `request_id`.'
                if op.get('parameters'):doc+='\n\n**Argumentos:** '+', '.join('`'+p['name']+'` ('+p['in']+')' for p in op['parameters'])+'.'
                request['description']=(custom+'\n\n'+doc).strip()
        visit(collection['item']);file.write_text(json.dumps(collection,indent=2,ensure_ascii=False)+'\n')
if __name__=='__main__':main()
