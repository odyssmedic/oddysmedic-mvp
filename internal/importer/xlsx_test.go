package importer

import (
	"archive/zip"
	"bytes"
	"os"
	"testing"
)

func TestSplitPreservesContinuationAndDetectsDuplicates(t *testing.T) {
	m, d := Split("P1. Primera\ncontinuación\nP2. Segunda\nP2. Duplicada")
	if m["P1"] != "Primera\ncontinuación" || m["P2"] != "Segunda" || len(d) != 1 || d[0] != "P2" {
		t.Fatalf("%v %v", m, d)
	}
}
func TestParseInlineXLSX(t *testing.T) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	files := map[string]string{"xl/workbook.xml": `<workbook xmlns:r="x"><sheets><sheet name="Datos" r:id="rId1"/></sheets></workbook>`, "xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>`, "xl/worksheets/sheet1.xml": `<worksheet><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>id_caso</t></is></c><c r="B1" t="inlineStr"><is><t>preguntas</t></is></c></row><row r="2"><c r="A2" t="inlineStr"><is><t>C-001</t></is></c><c r="B2" t="inlineStr"><is><t>P1. Pregunta</t></is></c></row></sheetData></worksheet>`}
	for name, data := range files {
		f, _ := w.Create(name)
		f.Write([]byte(data))
	}
	w.Close()
	cases, r, err := Parse(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 1 || r.Questions != 1 || len(r.Issues) == 0 {
		t.Fatalf("%+v", r)
	}
}
func TestRealTemplate(t *testing.T) {
	path := os.Getenv("TEST_XLSX_PATH")
	if path == "" {
		t.Skip("TEST_XLSX_PATH no configurado")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cases, r, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 26 || r.Questions != 98 {
		t.Fatalf("casos=%d preguntas=%d", len(cases), r.Questions)
	}
	duplicate := false
	for _, i := range r.Issues {
		if i.Question == "P2" && i.Column == "J" {
			duplicate = true
		}
	}
	if cases[1].Questions[0].Difficulty != "" || cases[1].Questions[1].Difficulty != "" {
		t.Fatal("dificultad duplicada fue interpretada como inequívoca")
	}
	if !duplicate {
		t.Fatal("no se detectó dificultad duplicada")
	}
}
