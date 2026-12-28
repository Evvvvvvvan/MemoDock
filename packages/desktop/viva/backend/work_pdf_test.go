package backend

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == PDFReaderFlag {
		os.Exit(PDFReader())
	}
	os.Exit(m.Run())
}

func TestWorkPDFText(t *testing.T) {
	var b strings.Builder
	b.WriteString("%PDF-1.4\n")
	stream := "BT /F1 11 Tf 10 80 Td (Atlas Beacon) Tj ET\n"
	offsets := []int{}
	for i, v := range []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Count 1 /Kids [3 0 R] >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(stream), stream),
	} {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, v)
	}
	start := b.Len()
	b.WriteString("xref\n0 6\n0000000000 65535 f \n")
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer\n<< /Root 1 0 R /Size 6 >>\nstartxref\n%d\n%%%%EOF\n", start)
	p := t.TempDir()
	db := newStoreFixture(t)
	if _, e := db.indexDocument(t.Context(), p, "map.pdf", "", "", []byte(b.String()), false); e != nil {
		t.Fatal(e)
	}
	hits, e := db.knowledgeMatches(p, "Beacon", false)
	if e != nil || len(hits) != 1 || !strings.Contains(str(hits[0]["text"]), "Page 1") {
		t.Fatal(hits, e)
	}
	if _, e = pdfText(t.Context(), []byte("%PDF-1.7\nnot a document")); e == nil {
		t.Fatal("接受无效PDF")
	}
}
