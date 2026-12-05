package nativefiles_test

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	"github.com/urmzd/humagen/pkg/nativefiles"
)

func TestOpenDocumentFormatsKeepEditableContent(t *testing.T) {
	for _, tc := range []struct{ ext, kind, input, visible string }{
		{"odt", "text", `{"title":"Launch","paragraphs":["Go  ahead\nToday"],"rows":[["Owner","Lee"]],"sources":["https://example.test"]}`, "Go  ahead\nToday"},
		{"ods", "spreadsheet", `{"rows":[["=1+1","Status"],["Launch","Open"]]}`, "=1+1"},
		{"odp", "presentation", `{"title":"Launch","slides":[{"title":"Plan","body":["Today"],"notes":"Discuss the budget","sources":["https://example.test"]}]}`, "Discuss the budget"},
	} {
		t.Run(tc.ext, func(t *testing.T) {
			data, err := nativefiles.Encode("plan."+tc.ext, tc.input)
			if err != nil {
				t.Fatal(err)
			}
			z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
			if err != nil {
				t.Fatal(err)
			}
			if first := z.File[0]; first.Name != "mimetype" || first.Method != zip.Store || len(first.Extra) != 0 {
				t.Fatalf("OpenDocument must start with an uncompressed mimetype: %+v", first.FileHeader)
			}
			if got := nativefiles.MIME("plan."+tc.ext, data); got != "application/vnd.oasis.opendocument."+tc.kind {
				t.Fatalf("media type = %q", got)
			}
			if got := nativefiles.MIME("plan.odf", data); got != "" {
				t.Fatalf("wrong extension identified as %q", got)
			}
			if _, err := nativefiles.Decode(data); err != nil {
				t.Fatalf("retained revision: %v", err)
			}
			if got, err := nativefiles.Text("plan."+tc.ext, data); err != nil || !strings.Contains(got, tc.visible) {
				t.Fatalf("authored text = %q (%v)", got, err)
			}
		})
	}
}
