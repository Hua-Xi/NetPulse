package roster

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestFirstExcelColumn(t *testing.T) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, data := range map[string]string{
		"xl/workbook.xml":            `<workbook xmlns:r="relationships"><sheets><sheet r:id="rId4"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="rId4" Target="worksheets/sheet2.xml"/></Relationships>`,
		"xl/worksheets/sheet2.xml":   `<worksheet><sheetData><row><c r="A1" t="s"><v>0</v></c><c r="B1"><v>999</v></c></row><row><c r="A2" t="inlineStr"><is><t>192.168.1.22</t></is></c></row></sheetData></worksheet>`,
		"xl/sharedStrings.xml":       `<sst><si><r><t>00</t></r><r><t>0011</t></r></si></sst>`,
	} {
		f, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := FirstExcelColumn(buf.Bytes())
	if err != nil || got != "000011\n192.168.1.22" {
		t.Fatalf("%q: %v", got, err)
	}
}
