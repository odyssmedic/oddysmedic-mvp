#!/usr/bin/env python3
"""Prepare a traceable LOCAL demonstration bank. Source documents are data only.

Never fabricates alternatives, answer keys, lab values or clinical approval.
Difficulty label repairs and competency mappings are explicitly recorded.
"""
import argparse,csv,hashlib,io,json,re,uuid
from collections import Counter
from pathlib import Path
from zipfile import ZipFile
from xml.etree import ElementTree as ET

VERSION='clinical-demo-v1'
NS={'s':'http://schemas.openxmlformats.org/spreadsheetml/2006/main'}
LABEL=re.compile(r'^\s*(P\d+)[.)]\s*(.*)$',re.M)
NUM=re.compile(r'^\s*(\d+)[.)]\s*(.*)$',re.M)
# Explicit authoring proposal: source IDs refer to original field + numbered item.
# r=results, e=evolution, s=studies, f=followup, a=antecedents line.
CONTEXT={
 'C-002':[['r1','r2','r3','r4'],[],['f1'],['r5','r6','f2','f3','f4']],
 'C-003':[['r1','r2','r3','r4','r5','r6','r7'],[],['r8','e1','e2','e3','e4'],['e5','e6','e7','e8','e9']],
 'C-004':[['r1','r2'],['r3'],['r4','e1'],['f1']],
 'C-005':[['r1','r2','r3'],['r4','r5','e1'],['r6','f1'],['f2']],
 'C-006':[['r1','r2','r3','r4','r5'],['r6','r7','r8','r9','r10','r11'],['s1'],[]],
 'C-007':[['r1','r2','r3','r4','r5','r6','r7','r8','s1'],[],[],['e1','e2','e3','e4'],['e5']],
 'C-008':[['r1','r2','r3','r4'],['e1'],['e2'],['e3','f1']],
 'C-009':[['r1','r2','r3','r4','r5','r6','r7','r8','r9'],[],['r10','r11','f1'],['f2']],
 'C-010':[['r1','r2','r3'],['a3','a4'],[],['r4','r5','f3']],
 'C-011':[[],['r1','s1','s2'],[]],
 'C-012':[['r1','r2','r3','r4'],['s1'],[],['s2','e1'],['r5','e2','e3','e4']],
 'C-013':[['r1','r2','r3'],['a3'],['r4','r5','r6','r7','r8'],['e1']],
 'C-014':[[],['r1','r2','r3','r4','r5','r6'],[],['e1','f1','f2','f3']],
 'C-015':[['r1','r2'],['r3','r4','r5'],['e1']],
 'C-016':[['r1','s1'],['r2','r3','r4','r5','r6'],['e1'],['f1','f2']],
 'C-017':[['s1','s2'],['r1','s3'],[],['e1']],
 'C-018':[['r1','r2'],[],['r3','r4','r5']],
 'C-019':[['r1'],[],['a2','a3'],['r2','r3']],
 'C-020':[['r1','r2','r3'],[],['r4','r5'],['r6','r7','r8','f3']],
 'C-021':[['r1'],['r2','r3','r4','r5'],[]],
 'C-022':[['r1','r2','r3','r4','r5','r6','r7'],[],[]],
 'C-023':[['r1','r2','r3'],[],[],['f1','f2']],
 'C-024':[['r1'],['r2','r3','r4','r5'],[]],
 'C-025':[[],[],['r1','r2','r3','r4','r5','r6','r7','r8'],[]],
 'C-026':[['r1','r2','r3','r4'],['r5','r6'],['r7','r8','r9']],
}
FIELDS={'r':'resultados_y_conclusiones','e':'evolucion_durante_atencion','s':'estudios_y_hallazgos','f':'seguimiento'}
COMPETENCIES={'Tratamiento':'treatment_dosing','Interpretación':'tests_reasoning','Interpretación del resultado':'tests_reasoning','Selección de prueba':'tests_reasoning','Diagnóstico':'diagnosis','Diferencial':'diagnosis','Priorización':'initial_assessment','Gravedad':'initial_assessment','Seguimiento':'safety_adverse_effects','Complicación':'safety_adverse_effects','Límites de la evidencia':'tests_reasoning'}

def sections(text,pattern=LABEL):
 matches=list(pattern.finditer(text or ''));return [(m.group(1),text[m.end(1)+1:matches[i+1].start() if i+1<len(matches) else len(text)].strip()) for i,m in enumerate(matches)]
def mapping(text):
 pairs=sections(text);keys=[k for k,_ in pairs]
 if len(set(keys))!=len(keys):raise ValueError('Etiquetas duplicadas en un campo obligatorio')
 return dict(pairs)
def ident(value):return str(uuid.uuid5(uuid.NAMESPACE_URL,'odyss:'+VERSION+':'+value))
def workbook_rows(path):
 with ZipFile(path) as z:
  strings=[''.join(t.text or '' for t in item.findall('.//s:t',NS)) for item in ET.fromstring(z.read('xl/sharedStrings.xml'))]
  relationships={r.attrib['Id']:r.attrib['Target'] for r in ET.fromstring(z.read('xl/_rels/workbook.xml.rels'))}
  sheets=ET.fromstring(z.read('xl/workbook.xml'))
  sh=next(s for s in sheets.findall('.//s:sheet',NS) if s.attrib['name']=='Datos')
  target=relationships[sh.attrib['{http://schemas.openxmlformats.org/officeDocument/2006/relationships}id']].lstrip('/')
  if not target.startswith('xl/'):target='xl/'+target
  rows=[]
  for row in ET.fromstring(z.read(target)).findall('.//s:row',NS):
   values={}
   for cell in row.findall('s:c',NS):
    v=cell.find('s:v',NS);value=v.text if v is not None else ''
    values[cell.attrib['r'].rstrip('0123456789')]=strings[int(value)] if cell.attrib.get('t')=='s' and value else value
   rows.append(values)
  return {r.get('A'):{rows[0].get(k,k):v for k,v in r.items()} for r in rows[1:] if r.get('A')}
def competence(dimension,phase):
 if dimension=='Siguiente conducta':return 'tests_reasoning' if phase=='Pruebas' else 'treatment_dosing'
 if dimension=='Interpretación' and phase=='Diagnóstico':return 'diagnosis'
 return COMPETENCIES[dimension]
def build(csv_path,xlsx_path):
 raw=csv_path.read_bytes();encoding='utf-8-sig'
 try:text=raw.decode(encoding)
 except UnicodeDecodeError:encoding='cp1252';text=raw.decode(encoding)
 dialect=csv.Sniffer().sniff(text[:15000],delimiters=';,\t')
 rows=[{k:(v or '').strip() for k,v in r.items()} for r in csv.DictReader(io.StringIO(text),dialect=dialect) if r.get('id_caso','').strip()]
 original=workbook_rows(xlsx_path) if xlsx_path else {}
 result=[];issues=[];changes=[];summary=[];all_ids=set()
 for row in rows:
  key=row['id_caso'];row_changes=[]
  if key in all_ids:raise ValueError('Caso duplicado '+key)
  all_ids.add(key)
  for field,value in list(row.items()):
   old=original.get(key,{}).get(field,'').strip()
   if value!=old and '?' in value and old.encode('cp1252','replace').decode('cp1252')==value:
    row[field]=old;row_changes.append({'field':field,'reason':'Símbolos Unicode recuperados del XLSX original equivalente','before':value,'after':old})
  questions=mapping(row['preguntas']);phases=mapping(row['fase_clinica_por_pregunta']);dimensions=mapping(row['dimension_por_pregunta']);types=mapping(row['tipo_por_pregunta'])
  if key not in CONTEXT:
   if any(value!='Abierta' for value in types.values()):raise ValueError('Falta un plan explícito de contexto para '+key)
   issues.append({'case':key,'status':'excluded','reason':'Tres preguntas abiertas sobre un ensayo, no un caso individual; requiere evaluación humana.'});continue
  keys=sorted(questions,key=lambda k:int(k[1:]));difficulty_pairs=sections(row['dificultad_por_pregunta']);difficulty_keys=[k for k,_ in difficulty_pairs]
  difficulty_bad=len(set(difficulty_keys))!=len(difficulty_keys) or any(k not in difficulty_keys for k in keys)
  if difficulty_bad:
   # A proposal preserving every source value in row order, never estimating a new difficulty.
   if len(difficulty_pairs)<len(keys):raise ValueError('Dificultad sin dato de origen '+key)
   difficulties={k:difficulty_pairs[i][1] for i,k in enumerate(keys)}
   row_changes.append({'field':'dificultad_por_pregunta','reason':'Propuesta de reparación de etiquetas por orden de aparición; valores originales conservados','before':row['dificultad_por_pregunta'],'after':'\n'.join(f'{k}. {v}' for k,v in difficulties.items())})
  else:difficulties=dict(difficulty_pairs)
  for k,_ in difficulty_pairs:
   if k not in keys:issues.append({'case':key,'field':'dificultad_por_pregunta','reason':'Etiqueta sin pregunta correspondiente: '+k})
  items={}
  for prefix,field in FIELDS.items():
   for number,value in sections(row[field],NUM):items[prefix+number]=field+': '+value
  antecedents=[line.strip() for line in row['antecedentes'].splitlines() if line.strip()]
  for i,line in enumerate(antecedents,1):items['a'+str(i)]='Antecedentes ampliados: '+line
  base_antecedents='\n'.join(line for line in antecedents if not re.match(r'^(Pruebas|Seguimiento|Evolución|Tratamiento)\s*[—–-]',line))
  base=[]
  for label,field in [('Paciente','nombre_paciente'),('Edad','edad'),('Sexo','sexo'),('Motivo de consulta','motivo_consulta'),('Tiempo de enfermedad','tiempo_enfermedad'),('Alergias','alergias'),('Síntomas','sintomas_ingreso'),('Signos vitales','signos_vitales_ingreso'),('Exploración','examen_fisico_ingreso')]:
   if row[field]:base.append(label+': '+row[field]+(' '+row['unidad_edad'] if field=='edad' else ''))
  if base_antecedents:base.append('Antecedentes: '+base_antecedents)
  c={'id':ident(key),'topic_id':'','source_key':key,'title':row['motivo_consulta'] or row['tema'],'initial_context':'\n\n'.join(base),'status':'draft','demo':True,'questions':[],'context_blocks':[],'pearls':[]}
  references={f: mapping(row[f]) for f in ['opcion_a','opcion_b','opcion_c','opcion_d','opciones_correctas','respuestas_esperadas','justificacion_por_pregunta','retroalimentacion_por_pregunta']}
  if len(CONTEXT[key])!=len(keys):raise ValueError('Plan temporal incompleto '+key)
  prior=[];visible=set()
  for index,pkey in enumerate(keys):
   diff={'básica':'basic','basica':'basic','intermedia':'intermediate','avanzada':'advanced'}[difficulties[pkey].lower()]
   prompt=questions[pkey]
   if key=='C-002' and pkey=='P2':
    prompt='¿Qué estrategia inicial es más adecuada, entre estas alternativas, para el perfil presentado?'
    row_changes.append({'field':'preguntas','question':pkey,'reason':'Se elimina la mención a preferencias que el archivo no documenta','before':questions[pkey],'after':prompt})
   q={'id':ident(key+':'+pkey),'case_id':c['id'],'source_key':pkey,'prompt':prompt,'type':'single_choice','status':'draft','difficulty':diff,'competency':competence(dimensions[pkey],phases[pkey]),'tags':[phases[pkey],dimensions[pkey],'clinical_demo'],'options':[{'id':letter,'text':references['opcion_'+letter.lower()][pkey]} for letter in 'ABCD'],'correct_option_id':references['opciones_correctas'][pkey],'expected_answer':references['respuestas_esperadas'].get(pkey,''),'explanation':references['justificacion_por_pregunta'][pkey],'feedback':references['retroalimentacion_por_pregunta'][pkey],'source':row['referencia_fuente'],'requires_question_ids':prior[-1:]}
   if types[pkey]!='seleccion_unica' or q['correct_option_id'] not in 'ABCD' or any(not o['text'] for o in q['options']):raise ValueError('Pregunta SBA inválida '+key+':'+pkey)
   snippets=[]
   for ref in CONTEXT[key][index]:
    if ref not in items:raise ValueError('Contexto de origen ausente '+key+':'+ref)
    if ref not in visible:snippets.append(items[ref]);visible.add(ref)
   if index==0:
    if snippets:c['initial_context']+='\n\nDatos disponibles:\n'+'\n'.join(snippets)
   elif snippets:c['context_blocks'].append({'id':key+'-'+pkey,'text':f'Información disponible para {pkey}:\n'+'\n'.join(snippets),'after_question_ids':prior.copy()})
   c['questions'].append(q);prior.append(q['id'])
   c['pearls'].append(q['explanation'].split('\n')[0])
  metadata=dict(row)
  metadata.update({'preparation_version':VERSION,'source_csv_sha256':hashlib.sha256(raw).hexdigest(),'clinical_review_status':'pending','technical_review_status':'passed','content_kind':'clinical_demo','competency_mapping':json.dumps({q['source_key']:q['competency'] for q in c['questions']},ensure_ascii=False),'context_plan':json.dumps(dict(zip(keys,CONTEXT[key])),ensure_ascii=False),'preparation_changes':json.dumps(row_changes,ensure_ascii=False)})
  if xlsx_path:metadata['source_xlsx_sha256']=hashlib.sha256(xlsx_path.read_bytes()).hexdigest()
  c['editorial_metadata']=metadata;metadata['prepared_fingerprint']=hashlib.sha256(json.dumps(c,ensure_ascii=False,sort_keys=True).encode()).hexdigest();result.append(c);changes.extend({'case':key,**change} for change in row_changes)
  summary.append({'source_key':key,'topic':row['tema'],'questions':len(c['questions']),'competencies':dict(Counter(q['competency'] for q in c['questions'])),'difficulties':[q['difficulty'] for q in c['questions']],'changes':len(row_changes)})
 return {'version':VERSION,'source_csv_sha256':hashlib.sha256(raw).hexdigest(),'encoding':encoding,'delimiter':dialect.delimiter,'cases':result,'analysis':{'source_cases':len(rows),'source_questions':sum(len(mapping(r['preguntas'])) for r in rows),'prepared_cases':len(result),'prepared_questions':sum(len(c['questions']) for c in result),'clinical_review_status':'pending','issues':issues,'changes':changes,'case_summary':summary}}

def main():
 parser=argparse.ArgumentParser(description=__doc__);parser.add_argument('--csv',type=Path,required=True);parser.add_argument('--xlsx',type=Path);parser.add_argument('--output',type=Path,default=Path('data/clinical/prepared-bank.json'));args=parser.parse_args()
 bank=build(args.csv,args.xlsx);args.output.parent.mkdir(parents=True,exist_ok=True);args.output.write_text(json.dumps(bank,ensure_ascii=False,indent=2)+'\n',encoding='utf-8')
 analysis=bank['analysis'];report=args.output.with_suffix('.md')
 lines=['# Auditoría del banco clínico para integración local','',f"Fuente CSV SHA-256: `{bank['source_csv_sha256']}`.",'',f"{analysis['source_cases']} casos / {analysis['source_questions']} preguntas originales. {analysis['prepared_cases']} casos / {analysis['prepared_questions']} preguntas SBA preparados.",'','**Revisión clínica: pendiente.** Las claves y alternativas proceden del archivo. Las correspondencias de competencia y reparaciones de etiquetas son propuestas técnicas trazables.','', 'La LSTM recomienda; Go corrige. El contenido no sustituye historiales de estudiantes para entrenar la red.','', '| Caso | Tema | Preguntas | Dificultades | Cambios |','|---|---|---:|---|---:|']
 for item in analysis['case_summary']:lines.append(f"| {item['source_key']} | {item['topic']} | {item['questions']} | {', '.join(item['difficulties'])} | {item['changes']} |")
 lines+=['','## Hallazgos y decisiones','', '- Se excluye C-001 de la práctica automática: son tres preguntas abiertas de interpretación de un ensayo, sin paciente individual.', '- Se mantienen las tres a cinco preguntas originales por caso; no se rellenan cuotas con preguntas inventadas.', '- Se recuperan símbolos perdidos en CSV solo cuando la versión Unicode del XLSX reproduce exactamente el texto CSV al exportarse a CP1252.', '- El contexto inicial omite diagnóstico, planes de tratamiento, resultados futuros y entrevistas aún no realizadas. Cada bloque posterior exige responder las preguntas anteriores.', '- Los títulos de pacientes usan el motivo de consulta, evitando revelar el diagnóstico en el título del caso.', '- Se reparan las etiquetas de dificultad por orden de aparición manteniendo sus valores; esas asignaciones siguen sujetas a revisión educativa.', '- Las cinco competencias de la LSTM se conservan. Las dimensiones originales y el mapeo propuesto quedan en metadatos.', '- Las perlas de cierre son resúmenes extraídos de las explicaciones existentes, sin generación clínica nueva.', '- C-002/P2 elimina la referencia a preferencias no documentadas.', '- La versión de contenido y las claves exactas recibidas por cada sesión quedan congeladas en PostgreSQL.','', '## Correcciones detalladas','']
 for change in analysis['changes']:lines.append(f"- {change['case']} / {change['field']} / {change.get('question','')}: {change['reason']}.")
 lines += ['', '## Límites de adaptación', '', 'Un caso secuencial puede tener una sola pregunta elegible en cada paso. La LSTM debe respetar ese orden y no se afirma que cambie la pregunta cuando no existen alternativas. La ruta integral de Endocrinología puede ofrecer casos diferentes usando el mismo contenido, sin duplicar pacientes.', '', '## Referencias consultadas', '', '[Guía Endocrine Society 2025](https://www.endocrine.org/clinical-practice-guidelines/primary-aldosteronism-2): comprobación de símbolos y umbrales del caso C-013; no equivale a revisión clínica de los 25 casos.']
 lines += ['', '## Asignaciones por pregunta y datos visibles', '', 'Las referencias r/e/s/f/a corresponden a resultados, evolución, estudios, seguimiento y líneas de antecedentes del archivo. Son propuestas explícitas de montaje de la demo, sujetas a revisión clínica.', '', '| Caso | Pregunta | Competencia propuesta | Dificultad | Nuevos datos autorizados |', '|---|---|---|---|---|']
 for c in bank['cases']:
  plan=json.loads(c['editorial_metadata']['context_plan'])
  for q in c['questions']:lines.append(f"| {c['source_key']} | {q['source_key']} | {q['competency']} | {q['difficulty']} | {', '.join(plan[q['source_key']]) or 'Sin datos nuevos'} |")
 report.write_text('\n'.join(lines)+'\n',encoding='utf-8');print(json.dumps({k:v for k,v in analysis.items() if k not in ['issues','changes','case_summary']},ensure_ascii=False));print('Audit:',report)
if __name__=='__main__':main()
