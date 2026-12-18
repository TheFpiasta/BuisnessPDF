package generator

import (
	"strings"
	"testing"
)

// printFunctions calls each public print function with the given style.
var printFunctions = []struct {
	name  string
	print func(core *PDFGenerator, styleStr string)
}{
	{name: "PrintPdfText", print: func(c *PDFGenerator, s string) { c.PrintPdfText("Summe", s, "L") }},
	{name: "PrintLnPdfText", print: func(c *PDFGenerator, s string) { c.PrintLnPdfText("Summe", s, "L") }},
	{name: "PrintPdfTextFormatted", print: func(c *PDFGenerator, s string) {
		c.PrintPdfTextFormatted("Summe", s, "LM", "", false, Color{}, 10, 40)
	}},
}

func newOpenSansGenerator(t *testing.T) *PDFGenerator {
	t.Helper()

	data := _defaultMetaData
	data.FontName = "OpenSans"
	core, err := NewPDFGenerator(data, false, &_logger, func() {}, func(isLastPage bool) {})
	if err != nil {
		t.Fatalf("create OpenSans generator: %v", err)
	}
	core.NewPage()

	return core
}

func TestPrintFunctions_styleOfTheFont(t *testing.T) {
	t.Chdir("..") // the OpenSans font files live in the repository root

	fonts := []struct {
		name         string
		newGenerator func(t *testing.T) *PDFGenerator
		valid        []string
		invalid      []string
		allowed      string // the allowed styles the error message lists
	}{
		{
			name:         "built-in font Arial",
			newGenerator: newTestGenerator,
			valid:        []string{"", "b", "i", "bi", "IB", "B", "u", "s", "bu", "BIS"},
			invalid:      []string{"l", "m", "x", "bb"},
			allowed:      `"", "b", "i", "bi"`,
		},
		{
			name:         "OpenSans",
			newGenerator: newOpenSansGenerator,
			valid:        []string{"", "l", "i", "b", "m", "B", "bu", "MS"},
			invalid:      []string{"bi", "x", "lb"},
			allowed:      `"", "l", "i", "b", "m"`,
		},
	}

	for _, font := range fonts {
		for _, function := range printFunctions {
			for _, style := range font.valid {
				t.Run(font.name+"/"+function.name+"/valid "+style, func(t *testing.T) {
					core := font.newGenerator(t)

					function.print(core, style)

					if err := core.GetError(); err != nil {
						t.Errorf("style %q: error = %v, want none", style, err)
					}
				})
			}
			for _, style := range font.invalid {
				t.Run(font.name+"/"+function.name+"/invalid "+style, func(t *testing.T) {
					core := font.newGenerator(t)

					function.print(core, style)

					err := core.GetError()
					if err == nil {
						t.Fatalf("style %q: got no error", style)
					}
					for _, part := range []string{function.name + ": styleStr " + `"` + style + `"`, font.allowed, `(text "Summe")`} {
						if !strings.Contains(err.Error(), part) {
							t.Errorf("error %q does not contain %q", err.Error(), part)
						}
					}
				})
			}
		}
	}
}

func TestIsCellAlign(t *testing.T) {
	tests := []struct {
		alignStr string
		want     bool
	}{
		{alignStr: "", want: true},
		{alignStr: "L", want: true},
		{alignStr: "LM", want: true},
		{alignStr: "MR", want: true},
		{alignStr: "CT", want: true},
		{alignStr: "RB", want: true},
		{alignStr: "LA", want: true},
		{alignStr: "M", want: true},
		{alignStr: "J", want: true},
		{alignStr: "LR", want: false},
		{alignStr: "TB", want: false},
		{alignStr: "LMM", want: false},
		{alignStr: "lm", want: false},
		{alignStr: "JL", want: false},
		{alignStr: "X", want: false},
		{alignStr: "L M", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.alignStr, func(t *testing.T) {
			if got := isCellAlign(tt.alignStr); got != tt.want {
				t.Errorf("isCellAlign(%q) = %v, want %v", tt.alignStr, got, tt.want)
			}
		})
	}
}

func TestPrintPdfTextFormatted_invalidAlignNamesValue(t *testing.T) {
	core := newTestGenerator(t)

	core.PrintPdfTextFormatted("Netto", "", "LR", "", false, Color{}, 10, 40)

	assertMessage(t, core.GetError(), "PrintPdfTextFormatted: alignStr", `"LR"`, `(text "Netto")`)
}
