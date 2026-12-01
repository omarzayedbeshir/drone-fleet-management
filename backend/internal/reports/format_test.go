package reports

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
)

func TestCSVProtectionAndUnicode(t *testing.T) {
	data, err := CSV(Table{Headers: []string{"Name", "Value"}, Rows: [][]string{{"مصر", " =1+1"}, {"a,b", "hello\nworld"}}})
	if err != nil {
		t.Fatal(err)
	}
	r, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil || len(r) != 3 || r[1][0] != "مصر" || r[1][1] != "' =1+1" || r[2][0] != "a,b" || r[2][1] != "hello\nworld" {
		t.Fatalf("%q %v", r, err)
	}
}
func TestPDFPagesAndEscaping(t *testing.T) {
	table := Table{Title: "Test", Headers: []string{"Name"}}
	for i := 0; i < 100; i++ {
		table.Rows = append(table.Rows, []string{`a(b)\c`})
	}
	data := string(PDF(table))
	if !strings.HasPrefix(data, "%PDF-1.4") || !strings.Contains(data, `a\(b\)\\c`) || !strings.Contains(data, "Page 2 of") || !strings.HasSuffix(data, "%%EOF\n") {
		t.Fatal("Invalid PDF structure or missing content")
	}
}
