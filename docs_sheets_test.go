package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mkZ(t *testing.T, files map[string]string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "f.zip")
	f, _ := os.Create(p)
	zw := zip.NewWriter(f)
	for n, c := range files {
		w, _ := zw.Create(n)
		w.Write([]byte(c))
	}
	zw.Close()
	f.Close()
	return p
}

func flat(bs []block) string {
	var sb strings.Builder
	var walk func([]block)
	walk = func(bs []block) {
		for _, b := range bs {
			sb.WriteString(b.Text)
			for _, r := range b.Runs {
				sb.WriteString(r.T)
			}
			sb.WriteString("|")
			for _, row := range b.Rows {
				for _, c := range row {
					walk(c)
				}
			}
		}
	}
	walk(bs)
	return sb.String()
}

func TestCSV(t *testing.T) {
	d := newBuilder()
	parseDelimited("name;qty\n\"a;b\";3\nc;4\n", false, d)
	r := d.result("x.csv", "csv")
	s := flat(r.Blocks)
	for _, w := range []string{"name", "a;b", "qty", "4"} {
		if !strings.Contains(s, w) {
			t.Fatalf("missing %q in %s", w, s)
		}
	}
}

func TestXlsx(t *testing.T) {
	p := mkZ(t, map[string]string{
		"xl/workbook.xml":            `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Sales" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/sharedStrings.xml":       `<sst><si><t>Item</t></si><si><t>Widget</t></si></sst>`,
		"xl/styles.xml":              `<styleSheet><cellXfs><xf numFmtId="0"/><xf numFmtId="14"/></cellXfs></styleSheet>`,
		"xl/worksheets/sheet1.xml":   `<worksheet><sheetData><row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="inlineStr"><is><t>When</t></is></c></row><row r="2"><c r="A2" t="s"><v>1</v></c><c r="B2" s="1"><v>45000</v></c></row></sheetData></worksheet>`,
	})
	d := newBuilder()
	if err := parseXlsx(p, d); err != nil {
		t.Fatal(err)
	}
	s := flat(d.result("x", "xlsx").Blocks)
	for _, w := range []string{"Item", "Widget", "2023-03-15"} {
		if !strings.Contains(s, w) {
			t.Fatalf("missing %q in %s", w, s)
		}
	}
}

func TestOds(t *testing.T) {
	p := mkZ(t, map[string]string{"content.xml": `<office:document-content xmlns:office="o" xmlns:table="t" xmlns:text="x"><office:body><office:spreadsheet><table:table table:name="S1"><table:table-row><table:table-cell office:value-type="string"><text:p>Hello</text:p></table:table-cell><table:table-cell office:value-type="float" office:value="7"><text:p>7</text:p></table:table-cell></table:table-row></table:table></office:spreadsheet></office:body></office:document-content>`})
	d := newBuilder()
	if err := parseOds(p, d); err != nil {
		t.Fatal(err)
	}
	s := flat(d.result("x", "ods").Blocks)
	if !strings.Contains(s, "Hello") || !strings.Contains(s, "7") {
		t.Fatal(s)
	}
}

func TestPptx(t *testing.T) {
	slide := `<p:sld xmlns:p="p" xmlns:a="a"><p:cSld><p:spTree><p:sp><p:nvSpPr><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr><p:txBody><a:p><a:r><a:t>Big Idea</a:t></a:r></a:p></p:txBody></p:sp><p:sp><p:nvSpPr><p:nvPr><p:ph idx="1"/></p:nvPr></p:nvSpPr><p:txBody><a:p><a:pPr lvl="1"/><a:r><a:t>Point one</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:sld>`
	notes := `<p:notes xmlns:p="p" xmlns:a="a"><p:cSld><p:spTree><p:sp><p:nvSpPr><p:nvPr><p:ph type="body" idx="1"/></p:nvPr></p:nvSpPr><p:txBody><a:p><a:r><a:t>Say hello</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:notes>`
	p := mkZ(t, map[string]string{
		"ppt/presentation.xml":             `<p:presentation xmlns:p="p" xmlns:r="r"><p:sldIdLst><p:sldId id="256" r:id="rId2"/></p:sldIdLst></p:presentation>`,
		"ppt/_rels/presentation.xml.rels":  `<Relationships><Relationship Id="rId2" Target="slides/slide1.xml"/></Relationships>`,
		"ppt/slides/slide1.xml":            slide,
		"ppt/slides/_rels/slide1.xml.rels": `<Relationships><Relationship Id="rId1" Type="http://x/relationships/notesSlide" Target="../notesSlides/notesSlide1.xml"/></Relationships>`,
		"ppt/notesSlides/notesSlide1.xml":  notes,
	})
	d := newBuilder()
	if err := parsePptx(p, d); err != nil {
		t.Fatal(err)
	}
	s := flat(d.result("x", "pptx").Blocks)
	for _, w := range []string{"1. Big Idea", "Point one", "Notes: Say hello"} {
		if !strings.Contains(s, w) {
			t.Fatalf("missing %q in %s", w, s)
		}
	}
}

func TestOdp(t *testing.T) {
	p := mkZ(t, map[string]string{"content.xml": `<office:document-content xmlns:office="o" xmlns:draw="d" xmlns:presentation="p" xmlns:text="x"><office:body><office:presentation><draw:page draw:name="page1"><draw:frame presentation:class="title"><draw:text-box><text:p>Intro</text:p></draw:text-box></draw:frame><draw:frame presentation:class="outline"><draw:text-box><text:list><text:list-item><text:p>First</text:p></text:list-item></text:list></draw:text-box></draw:frame></draw:page></office:presentation></office:body></office:document-content>`})
	d := newBuilder()
	if err := parseOdp(p, d); err != nil {
		t.Fatal(err)
	}
	s := flat(d.result("x", "odp").Blocks)
	if !strings.Contains(s, "1. Intro") || !strings.Contains(s, "First") {
		t.Fatal(s)
	}
}
