package generator

import (
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// copyFontFiles copies every TTF file of the repository's fonts directory into directory.
func copyFontFiles(t *testing.T, directory string) {
	t.Helper()

	files, err := filepath.Glob(filepath.Join("..", "fonts", "*.ttf"))
	if err != nil || len(files) == 0 {
		t.Fatalf("find font files: %v (found %d)", err, len(files))
	}
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		if err := os.WriteFile(filepath.Join(directory, filepath.Base(file)), content, 0o600); err != nil {
			t.Fatalf("copy %s: %v", file, err)
		}
	}
}

// printInEveryOpenSansStyle creates an OpenSans generator and prints text in every offered style, returning the first error.
func printInEveryOpenSansStyle() error {
	data := _defaultMetaData
	data.FontName = FontOpenSans
	core, err := NewPDFGenerator(data, false, &_logger, func() {}, func(isLastPage bool) {})
	if err != nil {
		return err
	}
	core.NewPage()
	for _, style := range []string{"", "l", "i", "b", "m"} {
		core.PrintPdfText("Größe 12,50 €", style, "L")
	}

	return core.GetError()
}

func TestNewPDFGenerator_relativeFontDirectoryFollowsTheWorkingDirectory(t *testing.T) {
	setFontDirectory(t, "fonts")
	t.Chdir("..") // the repository root holds the fonts directory
	if err := printInEveryOpenSansStyle(); err != nil {
		t.Fatalf("OpenSans generator from the repository root error = %v", err)
	}

	t.Chdir(t.TempDir())

	if err := printInEveryOpenSansStyle(); err == nil {
		t.Errorf("got no error from a working directory without a fonts directory, want the fonts not found")
	}
}

func TestNewPDFGenerator_configuredFontDirectoryIsReadOnce(t *testing.T) {
	fontDirectory := t.TempDir()
	copyFontFiles(t, fontDirectory)
	setFontDirectory(t, fontDirectory)
	if err := printInEveryOpenSansStyle(); err != nil {
		t.Fatalf("first OpenSans generator error = %v", err)
	}

	if err := os.RemoveAll(fontDirectory); err != nil {
		t.Fatalf("remove font directory: %v", err)
	}

	if err := printInEveryOpenSansStyle(); err != nil {
		t.Errorf("second OpenSans generator error = %v, want the fonts read by the first one", err)
	}
}

func TestNewPDFGenerator_documentsGeneratedAtTheSameTimeShareTheCachedFonts(t *testing.T) {
	// like the generation queue's workers; run with -race to catch a write into the shared font bytes
	fontDirectory := t.TempDir()
	copyFontFiles(t, fontDirectory)
	setFontDirectory(t, fontDirectory)
	const documents = 8
	errs := make(chan error, documents)

	var wg sync.WaitGroup
	for range documents {
		wg.Go(func() {
			data := _defaultMetaData
			data.FontName = FontOpenSans
			core, err := NewPDFGenerator(data, false, &_logger, func() {}, func(isLastPage bool) {})
			if err != nil {
				errs <- err
				return
			}
			core.NewPage()
			for _, style := range []string{"", "l", "i", "b", "m"} {
				core.PrintPdfText("Größe 12,50 €", style, "L")
			}
			// writing the PDF embeds the used glyphs of each font
			errs <- core.GetPdf().Output(io.Discard)
		})
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Errorf("document error = %v", err)
		}
	}
}

func TestNewPDFGenerator_failedFontReadIsRetried(t *testing.T) {
	fontDirectory := filepath.Join(t.TempDir(), "fonts")
	setFontDirectory(t, fontDirectory)
	if err := printInEveryOpenSansStyle(); err == nil {
		t.Fatalf("got no error for the missing font directory %s", fontDirectory)
	}

	if err := os.Mkdir(fontDirectory, 0o700); err != nil {
		t.Fatalf("create font directory: %v", err)
	}
	copyFontFiles(t, fontDirectory)

	if err := printInEveryOpenSansStyle(); err != nil {
		t.Errorf("OpenSans generator error = %v, want the fonts read once the directory exists", err)
	}
}
