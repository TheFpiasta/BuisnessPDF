package generator

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"codeberg.org/go-pdf/fpdf"
)

// FontOpenSans is the font family of the TrueType OpenSans fonts. MetaData.FontName must match it exactly to use them.
const FontOpenSans = "OpenSans"

// openSansFiles lists each offered OpenSans style with its font file, regular first, so a missing directory names the regular file.
var openSansFiles = []struct {
	style string
	file  string
}{
	{style: "", file: "OpenSans-Regular.ttf"},
	{style: "l", file: "OpenSans-Light.ttf"},
	{style: "i", file: "OpenSans-Italic.ttf"},
	{style: "b", file: "OpenSans-Bold.ttf"},
	{style: "m", file: "OpenSans-Medium.ttf"},
}

// openSansCache holds the file bytes of the OpenSans styles per absolute font directory,
// so each directory is read once per process. A failed read is not stored.
var openSansCache = struct {
	sync.Mutex
	stylesByDirectory map[string]map[string][]byte
}{
	stylesByDirectory: map[string]map[string][]byte{},
}

// registerOpenSans registers every offered OpenSans style in pdf, from the font files in directory
// (absolute or relative to the working directory).
func registerOpenSans(pdf *fpdf.Fpdf, directory string) error {
	styles, err := openSansStyles(directory)
	if err != nil {
		return err
	}

	// the PDF library only reads the bytes, so every document shares the cached ones
	for style, content := range styles {
		pdf.AddUTF8FontFromBytes(FontOpenSans, style, content)
	}

	return nil
}

// openSansStyles returns the file bytes of every offered OpenSans style by style, read from directory on its first use.
func openSansStyles(directory string) (map[string][]byte, error) {
	// a relative directory names another directory after a change of the working directory
	absoluteDirectory, err := filepath.Abs(directory)
	if err != nil {
		return nil, fmt.Errorf("resolve font directory %q: %w", directory, err)
	}

	openSansCache.Lock()
	defer openSansCache.Unlock()

	if styles, ok := openSansCache.stylesByDirectory[absoluteDirectory]; ok {
		return styles, nil
	}

	styles := map[string][]byte{}
	for _, font := range openSansFiles {
		content, err := os.ReadFile(filepath.Join(absoluteDirectory, font.file))
		if err != nil {
			return nil, fmt.Errorf("read font file: %w", err)
		}
		styles[font.style] = content
	}
	openSansCache.stylesByDirectory[absoluteDirectory] = styles

	return styles, nil
}
