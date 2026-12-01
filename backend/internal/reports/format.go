// Package reports renders bounded tabular exports without external services.
package reports

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strings"
	"unicode"
)

type Table struct {
	Title   string     `json:"title"`
	Headers []string   `json:"headers"`
	Rows    [][]string `json:"rows"`
}

// Prevent spreadsheet formula execution even after leading whitespace.
func safeCell(s string) string {
	t := strings.TrimLeftFunc(s, unicode.IsSpace)
	if strings.HasPrefix(s, "\t") || strings.HasPrefix(s, "\r") || strings.HasPrefix(s, "\n") || (len(t) > 0 && strings.ContainsRune("=+-@", rune(t[0]))) {
		return "'" + s
	}
	return s
}
func CSV(t Table) ([]byte, error) {
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	if err := w.Write(t.Headers); err != nil {
		return nil, err
	}
	for _, row := range t.Rows {
		cells := make([]string, len(row))
		for i, v := range row {
			cells[i] = safeCell(v)
		}
		if err := w.Write(cells); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return b.Bytes(), w.Error()
}

// PDF uses the standard Courier font, with non-ASCII characters rendered as
// explicit Unicode code point escapes (not silently dropped). CSV preserves UTF-8.
func printable(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 32 || r > 126:
			fmt.Fprintf(&b, "U+%04X", r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
func pdfEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `(`, `\(`, `)`, `\)`).Replace(s)
}
func wrap(s string, width int) []string {
	if s == "" {
		return []string{""}
	}
	out := []string{}
	for len(s) > width {
		out = append(out, s[:width])
		s = s[width:]
	}
	return append(out, s)
}
func PDF(t Table) []byte {
	lines := []string{fmt.Sprintf("Records: %d | timestamps UTC", len(t.Rows)), ""}
	if len(t.Rows) == 0 {
		lines = append(lines, "No records")
	}
	for i, row := range t.Rows {
		lines = append(lines, fmt.Sprintf("Record %d", i+1))
		for j, v := range row {
			label := ""
			if j < len(t.Headers) {
				label = t.Headers[j] + ": "
			}
			lines = append(lines, wrap(printable(label+v), 88)...)
		}
		lines = append(lines, "")
	}
	const perPage = 49
	pages := (len(lines) + perPage - 1) / perPage
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offsets := []int{0}
	obj := func(n int, body string) {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", n, body)
	}
	obj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	var kids strings.Builder
	for i := 0; i < pages; i++ {
		fmt.Fprintf(&kids, "%d 0 R ", 4+i*2)
	}
	obj(2, fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", pages, kids.String()))
	obj(3, "<< /Type /Font /Subtype /Type1 /BaseFont /Courier >>")
	for i := 0; i < pages; i++ {
		p := 4 + i*2
		obj(p, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>", p+1))
		var content strings.Builder
		fmt.Fprintf(&content, "BT /F1 15 Tf 32 802 Td (%s) Tj ET\nBT /F1 10 Tf 32 780 Td 14 TL (%s) Tj T*\n", pdfEscape(printable(t.Title)), pdfEscape(fmt.Sprintf("AeroSync | Page %d of %d", i+1, pages)))
		end := (i + 1) * perPage
		if end > len(lines) {
			end = len(lines)
		}
		for _, line := range lines[i*perPage : end] {
			fmt.Fprintf(&content, "(%s) Tj T*\n", pdfEscape(line))
		}
		content.WriteString("ET\n")
		obj(p+1, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", content.Len(), content.String()))
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offsets))
	for _, offset := range offsets[1:] {
		fmt.Fprintf(&b, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), xref)
	return b.Bytes()
}
