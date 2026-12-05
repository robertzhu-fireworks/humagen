package nativefiles

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"regexp"
	"strconv"
	"strings"
)

const odfNS = ` xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0" xmlns:presentation="urn:oasis:names:tc:opendocument:xmlns:presentation:1.0" xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0" xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0" office:version="1.3"`
const manifestNS = "urn:oasis:names:tc:opendocument:xmlns:manifest:1.0"
const odfMIME = "application/vnd.oasis.opendocument."

func odfType(ext string) string {
	switch ext {
	case "odt":
		return "text"
	case "ods":
		return "spreadsheet"
	case "odp":
		return "presentation"
	}
	return ""
}

var odfWhitespace = regexp.MustCompile(` +|&#x9;|&#xA;|&#xD;`)

func odfText(text string) string {
	return odfWhitespace.ReplaceAllStringFunc(esc(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")), func(s string) string {
		switch s {
		case "&#x9;":
			return "<text:tab/>"
		case "&#xA;":
			return "<text:line-break/>"
		default:
			return fmt.Sprintf(`<text:s text:c="%d"/>`, len(s))
		}
	})
}

func odfParagraphs(b *strings.Builder, values []string) {
	for _, value := range values {
		b.WriteString("<text:p>" + odfText(value) + "</text:p>")
	}
}

func odfTable(b *strings.Builder, name string, rows [][]string) {
	columns := 1
	for _, row := range rows {
		columns = max(columns, len(row))
	}
	fmt.Fprintf(b, `<table:table table:name="%s"><table:table-column table:number-columns-repeated="%d"/>`, name, columns)
	for _, row := range rows {
		b.WriteString("<table:table-row>")
		for _, s := range row {
			b.WriteString(`<table:table-cell office:value-type="string">`)
			odfParagraphs(b, []string{s})
			b.WriteString("</table:table-cell>")
		}
		if n := columns - len(row); n > 0 {
			fmt.Fprintf(b, `<table:table-cell table:number-columns-repeated="%d"/>`, n)
		}
		b.WriteString("</table:table-row>")
	}
	b.WriteString("</table:table>")
}

func odfFrame(b *strings.Builder, x, y, width, height, paragraphStyle string, values []string) {
	if len(values) == 0 {
		values = []string{""}
	}
	fmt.Fprintf(b, `<draw:frame svg:x="%scm" svg:y="%scm" svg:width="%scm" svg:height="%scm"><draw:text-box>`, x, y, width, height)
	for _, value := range values {
		b.WriteString(`<text:p text:style-name="` + paragraphStyle + `">` + odfText(value) + "</text:p>")
	}
	b.WriteString("</draw:text-box></draw:frame>")
}

func openDocument(kind string, d Document) ([]byte, error) {
	var body strings.Builder
	styles := ""
	switch kind {
	case "text":
		if len(d.Paragraphs) == 0 && len(d.Rows) == 0 {
			return nil, errors.New("native file: a document requires paragraphs or table rows")
		}
		if d.Title != "" {
			body.WriteString(`<text:h text:outline-level="1">` + odfText(d.Title) + "</text:h>")
		}
		odfParagraphs(&body, d.Paragraphs)
		if len(d.Rows) > 0 {
			odfTable(&body, "Table 1", d.Rows)
		}
		odfParagraphs(&body, d.Sources)
	case "spreadsheet":
		if len(d.Rows) == 0 {
			return nil, errors.New("native file: a spreadsheet requires rows")
		}
		odfTable(&body, "Sheet 1", d.Rows)
	case "presentation":
		if len(d.Slides) == 0 {
			return nil, errors.New("native file: a presentation requires slides")
		}
		styles = xmlFile(`<office:document-styles` + odfNS + `><office:styles><style:style style:name="SlideTitle" style:family="paragraph"><style:text-properties fo:font-size="30pt" fo:font-weight="bold"/></style:style><style:style style:name="SlideBody" style:family="paragraph"><style:text-properties fo:font-size="18pt"/></style:style></office:styles><office:automatic-styles><style:page-layout style:name="Wide"><style:page-layout-properties fo:page-width="28cm" fo:page-height="15.75cm" style:print-orientation="landscape"/></style:page-layout></office:automatic-styles><office:master-styles><style:master-page style:name="Default" style:page-layout-name="Wide"/></office:master-styles></office:document-styles>`)
		for i, slide := range d.Slides {
			fmt.Fprintf(&body, `<draw:page draw:name="Slide %d" draw:master-page-name="Default">`, i+1)
			title := slide.Title
			if i == 0 && d.Title != "" && d.Title != title {
				title = d.Title + "\n" + title
			}
			odfFrame(&body, "1", "0.8", "26", "3.2", "SlideTitle", []string{title})
			odfFrame(&body, "1", "4.3", "26", "10.5", "SlideBody", slide.Body)
			notes := append([]string{slide.Notes}, slide.Sources...)
			if i == 0 {
				notes = append(notes, d.Sources...)
			}
			body.WriteString("<presentation:notes><office:forms/>")
			odfFrame(&body, "1", "1", "24", "10", "SlideBody", notes)
			body.WriteString("</presentation:notes></draw:page>")
		}
	}
	mediaType := odfMIME + kind
	model, _ := json.Marshal(d)
	content := xmlFile("<office:document-content" + odfNS + "><office:body><office:" + kind + ">" + body.String() + "</office:" + kind + "></office:body></office:document-content>")
	manifest := `<manifest:manifest xmlns:manifest="` + manifestNS + `" manifest:version="1.3"><manifest:file-entry manifest:full-path="/" manifest:media-type="` + mediaType + `" manifest:version="1.3"/>`
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	// ODF readers identify the file from the first ZIP entry's fixed offset.
	n := uint64(len(mediaType))
	w, err := z.CreateRaw(&zip.FileHeader{Name: "mimetype", Method: zip.Store, CRC32: crc32.ChecksumIEEE([]byte(mediaType)), CompressedSize64: n, UncompressedSize64: n})
	if err != nil {
		return nil, err
	}
	if _, err = io.WriteString(w, mediaType); err != nil {
		return nil, err
	}
	write := func(name, text string) error {
		dst, err := z.Create(name)
		if err != nil {
			return err
		}
		_, err = io.WriteString(dst, text)
		return err
	}
	for _, part := range []struct{ path, mime, text string }{
		{"content.xml", "text/xml", content},
		{"styles.xml", "text/xml", styles},
		{modelPart, "application/json", string(model)},
	} {
		if part.text == "" {
			continue
		}
		if err := write(part.path, part.text); err != nil {
			return nil, err
		}
		manifest += `<manifest:file-entry manifest:full-path="` + part.path + `" manifest:media-type="` + part.mime + `"/>`
	}
	if err := write("META-INF/manifest.xml", xmlFile(manifest+"</manifest:manifest>")); err != nil {
		return nil, err
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func odfMedia(data []byte) string {
	const start = 30 + len("mimetype")
	if len(data) < start+len(odfMIME) || !bytes.Equal(data[:4], []byte("PK\x03\x04")) || string(data[30:start]) != "mimetype" {
		return ""
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(z.File) < 3 || len(z.File) > 700 || z.File[0].Name != "mimetype" ||
		z.File[0].Method != zip.Store || len(z.File[0].Extra) != 0 || z.File[0].UncompressedSize64 > 80 {
		return ""
	}
	media, err := z.File[0].Open()
	if err != nil {
		return ""
	}
	defer func() { _ = media.Close() }()
	content, err := io.ReadAll(io.LimitReader(media, 81))
	if err != nil {
		return ""
	}
	for _, file := range []string{"content.xml", "META-INF/manifest.xml"} {
		r, err := z.Open(file)
		if err != nil {
			return ""
		}
		_ = r.Close()
	}
	mime := string(content)
	switch mime {
	case odfMIME + "text", odfMIME + "spreadsheet", odfMIME + "presentation":
		return mime
	}
	return ""
}

func odfVisibleText(data []byte) (string, error) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	var text strings.Builder
	const textNS = "urn:oasis:names:tc:opendocument:xmlns:text:1.0"
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return strings.TrimSpace(text.String()), nil
		}
		if err != nil {
			return "", err
		}
		switch token := token.(type) {
		case xml.CharData:
			text.Write(token)
		case xml.StartElement:
			if token.Name.Space == textNS {
				switch token.Name.Local {
				case "s":
					count := 1
					for _, attr := range token.Attr {
						if attr.Name.Local == "c" {
							count, _ = strconv.Atoi(attr.Value)
						}
					}
					text.WriteString(strings.Repeat(" ", min(MaxText, max(0, count))))
				case "tab":
					text.WriteByte('\t')
				case "line-break":
					text.WriteByte('\n')
				}
			}
		case xml.EndElement:
			switch token.Name.Local {
			case "p", "h", "table-row":
				text.WriteByte('\n')
			case "table-cell":
				text.WriteByte('\t')
			}
		}
		if text.Len() > MaxInput {
			return "", errors.New("native file: authored text exceeds the read limit")
		}
	}
}
