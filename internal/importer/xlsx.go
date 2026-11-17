// Package importer interpreta Excel como datos no confiables. Nunca ejecuta
// instrucciones ni macros; conserva el original y reporta ambigüedades.
package importer

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"odyss/internal/domain"
	"regexp"
	"strconv"
	"strings"
)

type Issue struct {
	Sheet    string `json:"sheet"`
	Row      int    `json:"row"`
	Column   string `json:"column"`
	Question string `json:"question,omitempty"`
	Message  string `json:"message"`
}
type Report struct {
	ID        string  `json:"id"`
	Cases     int     `json:"cases"`
	Questions int     `json:"questions"`
	Imported  int     `json:"imported"`
	Issues    []Issue `json:"issues"`
}
type Run struct {
	Text string `xml:"t"`
}
type Rich struct {
	Text string `xml:"t"`
	Runs []Run  `xml:"r"`
}

func (r Rich) String() string {
	v := r.Text
	for _, x := range r.Runs {
		v += x.Text
	}
	return v
}

type cell struct {
	Ref    string `xml:"r,attr"`
	Type   string `xml:"t,attr"`
	Value  string `xml:"v"`
	Inline Rich   `xml:"is"`
}
type row struct {
	Number int    `xml:"r,attr"`
	Cells  []cell `xml:"c"`
}

var label = regexp.MustCompile(`^\s*(P\d+)[.)]\s*(.*)$`)

// Split permite que una respuesta P1 continúe en varias líneas; no asocia por
// posición porque eso ocultaría las etiquetas duplicadas de la plantilla.
func Split(s string) (map[string]string, []string) {
	out := map[string]string{}
	duplicates := []string{}
	current := ""
	for _, line := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		m := label.FindStringSubmatch(line)
		if m != nil {
			current = m[1]
			if _, ok := out[current]; ok {
				duplicates = append(duplicates, current)
				current = ""
				continue
			}
			out[current] = strings.TrimSpace(m[2])
		} else if current != "" {
			out[current] += "\n" + line
		}
	}
	return out, duplicates
}
func Parse(data []byte) ([]domain.Case, Report, error) {
	report := Report{ID: domain.ID(), Issues: []Issue{}}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, report, fmt.Errorf("archivo XLSX inválido")
	}
	files := map[string]*zip.File{}
	total := uint64(0)
	for _, f := range z.File {
		total += f.UncompressedSize64
		files[f.Name] = f
	}
	if total > 100<<20 {
		return nil, report, fmt.Errorf("XLSX descomprimido excede 100 MB")
	}
	read := func(name string, v any) error {
		f := files[name]
		if f == nil {
			return fmt.Errorf("falta %s", name)
		}
		r, e := f.Open()
		if e != nil {
			return e
		}
		defer r.Close()
		return xml.NewDecoder(io.LimitReader(r, 100<<20)).Decode(v)
	}
	var ss struct {
		Items []Rich `xml:"si"`
	}
	if files["xl/sharedStrings.xml"] != nil {
		if err = read("xl/sharedStrings.xml", &ss); err != nil {
			return nil, report, err
		}
	}
	var wb struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
			ID   string `xml:"id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err = read("xl/workbook.xml", &wb); err != nil {
		return nil, report, err
	}
	var rel struct {
		Items []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if err = read("xl/_rels/workbook.xml.rels", &rel); err != nil {
		return nil, report, err
	}
	target := ""
	for _, sh := range wb.Sheets {
		if sh.Name == "Datos" {
			for _, r := range rel.Items {
				if r.ID == sh.ID {
					target = r.Target
				}
			}
		}
	}
	if target == "" {
		return nil, report, fmt.Errorf("falta hoja Datos")
	}
	target = strings.TrimPrefix(target, "/")
	if !strings.HasPrefix(target, "xl/") {
		target = "xl/" + target
	}
	var sheet struct {
		Rows []row `xml:"sheetData>row"`
	}
	if err = read(target, &sheet); err != nil {
		return nil, report, err
	}
	if len(sheet.Rows) == 0 {
		return nil, report, fmt.Errorf("hoja Datos vacía")
	}
	headers := map[string]string{}
	cases := []domain.Case{}
	seen := map[string]bool{}
	for ri, r := range sheet.Rows {
		values := map[string]string{}
		for _, c := range r.Cells {
			col := strings.TrimRight(c.Ref, "0123456789")
			v := c.Value
			if c.Type == "s" {
				n, e := strconv.Atoi(v)
				if e != nil || n < 0 || n >= len(ss.Items) {
					return nil, report, fmt.Errorf("cadena compartida inválida")
				}
				v = ss.Items[n].String()
			} else if c.Type == "inlineStr" {
				v = c.Inline.String()
			}
			values[col] = strings.TrimSpace(v)
		}
		if ri == 0 {
			for col, v := range values {
				headers[col] = v
			}
			continue
		}
		d := map[string]string{}
		cols := map[string]string{}
		for col, header := range headers {
			cols[header] = col
		}
		for col, v := range values {
			d[headers[col]] = v
			cols[headers[col]] = col
		}
		key := d["id_caso"]
		if key == "" {
			continue
		}
		report.Cases++
		add := func(field, q, msg string) {
			report.Issues = append(report.Issues, Issue{"Datos", r.Number, cols[field], q, msg})
		}
		if seen[key] {
			add("id_caso", "", "id_caso duplicado")
			continue
		}
		seen[key] = true
		c := domain.Case{EditorialMetadata: d, ID: domain.ID(), SourceKey: key, Title: d["tema"], InitialContext: d["sintomas_ingreso"], Status: "draft", Questions: []domain.Question{}, Pearls: []string{}, Blocks: []domain.Block{}}
		if c.Title == "" {
			add("tema", "", "tema obligatorio")
		}
		if d["especialidad"] == "" {
			add("especialidad", "", "especialidad obligatoria")
		}
		fields := []string{"preguntas", "dificultad_por_pregunta", "fase_clinica_por_pregunta", "tipo_por_pregunta", "dimension_por_pregunta", "opcion_a", "opcion_b", "opcion_c", "opcion_d", "opcion_e", "opciones_correctas", "respuestas_esperadas", "justificacion_por_pregunta", "retroalimentacion_por_pregunta"}
		lists := map[string]map[string]string{}
		for _, f := range fields {
			m, dups := Split(d[f])
			lists[f] = m
			for _, p := range dups {
				delete(m, p)
				add(f, p, "etiqueta duplicada; requiere revisión")
			}
		}
		questions := lists["preguntas"]
		keys := []string{}
		for p := range questions {
			keys = append(keys, p)
		}
		sortKeys(keys)
		for _, f := range fields[1:] {
			for p := range lists[f] {
				if _, ok := questions[p]; !ok {
					add(f, p, "etiqueta sin pregunta correspondiente")
				}
			}
		}
		for _, p := range keys {
			report.Questions++
			q := domain.Question{ID: domain.ID(), CaseID: c.ID, SourceKey: p, Prompt: questions[p], Type: "single_choice", Status: "draft", Options: []domain.Option{}, Requires: []string{}, Tags: []string{}, Source: d["referencia_fuente"], ExpectedAnswer: lists["respuestas_esperadas"][p], Explanation: lists["justificacion_por_pregunta"][p], Feedback: lists["retroalimentacion_por_pregunta"][p]}
			typ := strings.ToLower(lists["tipo_por_pregunta"][p])
			if typ == "abierta" || typ == "open" {
				q.Type = "open"
			} else if typ != "seleccion_unica" && typ != "single_choice" {
				add("tipo_por_pregunta", p, "tipo desconocido o ausente")
			}
			switch strings.ToLower(lists["dificultad_por_pregunta"][p]) {
			case "básica", "basica", "basic":
				q.Difficulty = "basic"
			case "intermedia", "intermediate":
				q.Difficulty = "intermediate"
			case "avanzada", "advanced":
				q.Difficulty = "advanced"
			default:
				add("dificultad_por_pregunta", p, "dificultad ausente o inválida")
			}
			q.Tags = []string{lists["fase_clinica_por_pregunta"][p], lists["dimension_por_pregunta"][p]}
			add("dimension_por_pregunta", p, "asignar explícitamente una de las cinco competencias antes de publicar")
			for i, f := range []string{"opcion_a", "opcion_b", "opcion_c", "opcion_d", "opcion_e"} {
				if v := lists[f][p]; v != "" {
					q.Options = append(q.Options, domain.Option{ID: string(rune('A' + i)), Text: v})
				}
			}
			q.CorrectOptionID = strings.TrimSpace(lists["opciones_correctas"][p])
			if q.Type == "single_choice" {
				valid := false
				for _, o := range q.Options {
					if o.ID == q.CorrectOptionID {
						valid = true
					}
				}
				if len(q.Options) < 2 || !valid {
					add("opciones_correctas", p, "alternativas o clave correcta inválidas")
				}
			}
			for f, v := range map[string]string{"preguntas": q.Prompt, "justificacion_por_pregunta": q.Explanation, "retroalimentacion_por_pregunta": q.Feedback, "referencia_fuente": q.Source} {
				if v == "" {
					add(f, p, "campo obligatorio ausente")
				}
			}
			c.Questions = append(c.Questions, q)
		}
		// Las especialidades se transportan como metadato interno hasta resolver el tema.
		c.Blocks = []domain.Block{{ID: "import-specialty", Text: d["especialidad"]}}
		cases = append(cases, c)
	}
	if headers["A"] != "id_caso" {
		return nil, report, fmt.Errorf("encabezado id_caso ausente")
	}
	return cases, report, nil
}
func sortKeys(keys []string) {
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			a, _ := strconv.Atoi(strings.TrimPrefix(keys[i], "P"))
			b, _ := strconv.Atoi(strings.TrimPrefix(keys[j], "P"))
			if b < a {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
}
