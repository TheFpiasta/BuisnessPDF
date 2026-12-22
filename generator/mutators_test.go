package generator

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"testing"
)

var _defaultMetaData = MetaData{
	FontName:     "Arial",
	FontGapY:     1,
	FontSize:     1,
	MarginLeft:   1,
	MarginTop:    1,
	MarginRight:  1,
	MarginBottom: 1,
	Unit:         "mm",
}

// changed returns a copy of _defaultMetaData with change applied.
func changed(change func(data *MetaData)) MetaData {
	data := _defaultMetaData
	change(&data)

	return data
}

func TestPDFGenerator_GetCursor(t *testing.T) {
	tests := []struct {
		name      string
		setCursor bool
		setX      float64
		setY      float64
		wantX     float64
		wantY     float64
	}{
		{
			name:      "integer value",
			setCursor: false,
			setX:      0,
			setY:      0,
			wantX:     1,
			wantY:     1,
		},
		{
			name:      "float value",
			setCursor: true,
			setX:      12.4,
			setY:      32.9,
			wantX:     12.4,
			wantY:     32.9,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core := testGenerator(t)

			if tt.setCursor {
				core.SetUnsafeCursor(tt.setX, tt.setY)
			}
			gotX, gotY := core.GetCursor()

			if gotX != tt.wantX {
				t.Errorf("GetCursor() gotX = %v, want %v", gotX, tt.wantX)
			}
			if gotY != tt.wantY {
				t.Errorf("GetCursor() gotY = %v, want %v", gotY, tt.wantY)
			}
		})
	}
}

func TestPDFGenerator_GetError(t *testing.T) {
	tests := []struct {
		name    string
		setErr  string
		wantErr bool
	}{
		{
			name:    "set no pdf error",
			setErr:  "",
			wantErr: false,
		},
		{
			name:    "set pdf error",
			setErr:  "test",
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core := testGenerator(t)
			if tt.setErr != "" {
				core.SetError(errors.New(tt.setErr))
			}

			if err := core.GetError(); (err != nil) != tt.wantErr {
				t.Errorf("GetError() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestPDFGenerator_GetFontGapY(t *testing.T) {
	tests := []struct {
		name string
		data MetaData
		want float64
	}{
		{
			name: "integer value",
			data: _defaultMetaData,
			want: _defaultMetaData.FontGapY,
		},
		{
			name: "float value",
			data: changed(func(d *MetaData) { d.FontGapY = 9.6 }),
			want: 9.6,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core := generatorFor(t, tt.data)

			if got := core.GetFontGapY(); got != tt.want {
				t.Errorf("GetFontGapY() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPDFGenerator_GetFontName(t *testing.T) {
	tests := []struct {
		name string
		data MetaData
		want string
	}{
		{
			name: "Arial",
			data: _defaultMetaData,
			want: _defaultMetaData.FontName,
		},
		{
			name: "Times",
			data: changed(func(d *MetaData) { d.FontName = "Times" }),
			want: "Times",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core := generatorFor(t, tt.data)

			if got := core.GetFontName(); got != tt.want {
				t.Errorf("GetFontName() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPDFGenerator_GetFontSize(t *testing.T) {
	tests := []struct {
		name string
		data MetaData
		want float64
	}{
		{
			name: "integer value",
			data: _defaultMetaData,
			want: _defaultMetaData.FontSize,
		},
		{
			name: "float size",
			data: changed(func(d *MetaData) { d.FontSize = 0.6 }),
			want: 0.6,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core := generatorFor(t, tt.data)

			if got := core.GetFontSize(); got != tt.want {
				t.Errorf("GetFontSize() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPDFGenerator_GetMarginBottom(t *testing.T) {
	tests := []struct {
		name string
		data MetaData
		want float64
	}{
		{
			name: "integer value",
			data: _defaultMetaData,
			want: _defaultMetaData.MarginBottom,
		},
		{
			name: "float value",
			data: changed(func(d *MetaData) { d.MarginBottom = 8.7 }),
			want: 8.7,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core := generatorFor(t, tt.data)

			if got := core.GetMarginBottom(); got != tt.want {
				t.Errorf("GetMarginBottom() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPDFGenerator_GetMarginLeft(t *testing.T) {
	tests := []struct {
		name string
		data MetaData
		want float64
	}{
		{
			name: "integer value",
			data: _defaultMetaData,
			want: _defaultMetaData.MarginLeft,
		},
		{
			name: "float value",
			data: changed(func(d *MetaData) { d.MarginLeft = 6.7 }),
			want: 6.7,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core := generatorFor(t, tt.data)

			if got := core.GetMarginLeft(); got != tt.want {
				t.Errorf("GetMarginLeft() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPDFGenerator_GetMarginRight(t *testing.T) {
	tests := []struct {
		name string
		data MetaData
		want float64
	}{
		{
			name: "integer value",
			data: _defaultMetaData,
			want: _defaultMetaData.MarginRight,
		},
		{
			name: "float value",
			data: changed(func(d *MetaData) { d.MarginRight = 0.9 }),
			want: 0.9,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core := generatorFor(t, tt.data)

			if got := core.GetMarginRight(); got != tt.want {
				t.Errorf("GetMarginRight() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPDFGenerator_GetMarginTop(t *testing.T) {
	tests := []struct {
		name string
		data MetaData
		want float64
	}{
		{
			name: "integer value",
			data: _defaultMetaData,
			want: _defaultMetaData.MarginTop,
		},
		{
			name: "float value",
			data: changed(func(d *MetaData) { d.MarginTop = 4.4 }),
			want: 4.4,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core := generatorFor(t, tt.data)

			if got := core.GetMarginTop(); got != tt.want {
				t.Errorf("GetMarginTop() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPDFGenerator_cursorSetters(t *testing.T) {
	setCursor := func(c *PDFGenerator, x, y float64) { c.SetCursor(x, y) }
	setUnsafeCursor := func(c *PDFGenerator, x, y float64) { c.SetUnsafeCursor(x, y) }

	// the printable area of _defaultMetaData is [1, 209] x [1, 296], the page [0, 210] x [0, 297]
	tests := []struct {
		name    string
		set     func(core *PDFGenerator, x, y float64)
		x, y    float64
		wantErr bool
	}{
		{name: "SetCursor/correct input", set: setCursor, x: 10, y: 8.5},
		{name: "SetCursor/too small x", set: setCursor, x: 0.9, y: 8.5, wantErr: true},
		{name: "SetCursor/too small y", set: setCursor, x: 10, y: 0.9, wantErr: true},
		{name: "SetCursor/too big x", set: setCursor, x: 1000, y: 8.5, wantErr: true},
		{name: "SetCursor/too big y", set: setCursor, x: 10, y: 850, wantErr: true},
		{name: "SetUnsafeCursor/correct input", set: setUnsafeCursor, x: 0.9, y: 12},
		{name: "SetUnsafeCursor/too small x", set: setUnsafeCursor, x: -1, y: 12, wantErr: true},
		{name: "SetUnsafeCursor/too small y", set: setUnsafeCursor, x: 0.9, y: -6.6, wantErr: true},
		{name: "SetUnsafeCursor/too big x", set: setUnsafeCursor, x: 3698, y: 12, wantErr: true},
		{name: "SetUnsafeCursor/too big y", set: setUnsafeCursor, x: 0.9, y: 5813, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core := testGenerator(t)
			// a rejected position leaves the cursor at the top left margin, where the new page put it
			wantX, wantY := _defaultMetaData.MarginLeft, _defaultMetaData.MarginTop
			if !tt.wantErr {
				wantX, wantY = tt.x, tt.y
			}

			tt.set(core, tt.x, tt.y)

			if gotErr := core.GetError() != nil; gotErr != tt.wantErr {
				t.Errorf("error set = %v, want %v (error %v)", gotErr, tt.wantErr, core.GetError())
			}
			if x, y := core.GetCursor(); x != wantX || y != wantY {
				t.Errorf("cursor = %v %v, want %v %v", x, y, wantX, wantY)
			}
		})
	}
}

func TestPDFGenerator_SetError(t *testing.T) {
	type args struct {
		err error
	}
	tests := []struct {
		name string
		args args
	}{
		{
			name: "nil err",
			args: args{err: nil},
		},
		{
			name: "errors",
			args: args{err: errors.New("test error")},
		},
		{
			name: "wrapped error",
			args: args{err: fmt.Errorf("context: %w", errors.New("test error"))},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core := testGenerator(t)
			core.SetError(tt.args.err)

			if got := core.GetError(); !reflect.DeepEqual(got, tt.args.err) {
				t.Errorf("GetError() = %v, want %v", got, tt.args.err)
			}
		})
	}
}

func TestPDFGenerator_SetFontGapY(t *testing.T) {
	type args struct {
		fontGapY float64
	}
	tests := []struct {
		name    string
		args    args
		want    float64
		wantErr bool
	}{
		{
			name:    "integer value",
			args:    args{fontGapY: 6},
			want:    6,
			wantErr: false,
		},
		{
			name:    "float value",
			args:    args{fontGapY: 3.14},
			want:    3.14,
			wantErr: false,
		},
		{
			name:    "too small value",
			args:    args{fontGapY: -3.14},
			want:    _defaultMetaData.FontGapY,
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core := testGenerator(t)

			core.SetFontGapY(tt.args.fontGapY)
			if gotErr := core.pdf.Err(); gotErr != tt.wantErr {
				t.Errorf("SetFontGapY() get error = %v, want %v", gotErr, tt.wantErr)
			}

			if got := core.GetFontGapY(); got != tt.want {
				t.Errorf("SetFontGapY() font gap y = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPDFGenerator_SetFontSize(t *testing.T) {
	type args struct {
		textSize float64
	}
	tests := []struct {
		name    string
		args    args
		want    float64
		wantErr bool
	}{
		{
			name:    "integer value",
			args:    args{textSize: 18},
			want:    18,
			wantErr: false,
		},
		{
			name:    "float value",
			args:    args{textSize: 2.3},
			want:    2.3,
			wantErr: false,
		},
		{
			name:    "too small value",
			args:    args{textSize: 0},
			want:    _defaultMetaData.FontSize,
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core := testGenerator(t)

			core.SetFontSize(tt.args.textSize)
			if gotErr := core.pdf.Err(); gotErr != tt.wantErr {
				t.Errorf("SetFontSize() get error = %v, want %v", gotErr, tt.wantErr)
			}

			if got := core.GetFontSize(); got != tt.want {
				t.Errorf("SetFontSize() font size = %v, want %v", got, tt.want)
			}
		})
	}
}

// mmPerPt converts a font size in points into mm: 1 pt is 1/72 inch, 1 inch is 25.4 mm.
const mmPerPt = 25.4 / 72

func TestPDFGenerator_SetFontSize_geometryUsesTheNewSizeAtOnce(t *testing.T) {
	// _defaultMetaData starts at 1 pt with a line gap of 1 mm; nothing is printed between SetFontSize and the measured call
	t.Run("NewLine moves one line of the new size down", func(t *testing.T) {
		core := testGenerator(t)
		core.SetCursor(10, 20)

		core.SetFontSize(30)
		core.NewLine(10)

		assertCursor(t, core, 10, 20+30*mmPerPt+1)
	})

	t.Run("PreviousLine moves one line of the new size up", func(t *testing.T) {
		core := testGenerator(t)
		core.SetCursor(10, 100)

		core.SetFontSize(30)
		core.PreviousLine(10)

		assertCursor(t, core, 10, 100-30*mmPerPt-1)
	})

	t.Run("a table header row is as tall as one line of the new size plus the gap above and below", func(t *testing.T) {
		core := testGenerator(t)
		core.SetCursor(10, 20)

		core.SetFontSize(10)
		core.PrintTableHeader([]string{"Pos"}, []float64{20}, []string{"LM"})

		assertCursor(t, core, 10, 20+10*mmPerPt+2*1)
	})

	t.Run("a string measured at twice the size is twice as long", func(t *testing.T) {
		core := testGenerator(t)

		core.SetFontSize(10)
		length10 := core.ComputeStringLength("Summe")
		core.SetFontSize(20)
		length20 := core.ComputeStringLength("Summe")

		if math.Abs(length20-2*length10) > 1e-9 {
			t.Errorf("length at 20 pt = %v, want twice the length at 10 pt %v", length20, length10)
		}
	})

	t.Run("GetFontSize returns the new size", func(t *testing.T) {
		core := testGenerator(t)

		core.SetFontSize(12.5)

		if got := core.GetFontSize(); got != 12.5 {
			t.Errorf("GetFontSize() = %v, want 12.5", got)
		}
	})
}

func TestPDFGenerator_GetPrintableWidth(t *testing.T) {
	tests := []struct {
		name string
		data MetaData
		want float64
	}{
		{name: "A4 portrait with 1 mm margins", data: _defaultMetaData, want: 210 - 2},
		{name: "A4 portrait with the DIN 5008 body margins", data: changed(func(d *MetaData) { d.MarginLeft, d.MarginRight = 25, 20 }), want: 165},
		{name: "A4 landscape", data: changed(func(d *MetaData) { d.Orientation, d.MarginLeft, d.MarginRight = "L", 10, 15 }), want: 297 - 25},
		{name: "inches", data: changed(func(d *MetaData) { d.Unit, d.PageSize, d.MarginLeft, d.MarginRight = "in", "Letter", 1, 0.5 }), want: 8.5 - 1.5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core := generatorFor(t, tt.data)

			if got := core.GetPrintableWidth(); math.Abs(got-tt.want) > 0.01 {
				t.Errorf("GetPrintableWidth() = %v, want %v", got, tt.want)
			}
		})
	}
}

// threePageGenerator returns a generator with three pages, standing on the third.
func threePageGenerator(t *testing.T) *PDFGenerator {
	t.Helper()

	core := testGenerator(t)
	core.NewPage()
	core.NewPage()

	return core
}

func TestPDFGenerator_GetTotalNumber_isThePageCountOnEveryPage(t *testing.T) {
	core := threePageGenerator(t)

	for _, page := range []int{1, 2, 3} {
		core.GoToPage(page)

		if got := core.GetTotalNumber(); got != 3 {
			t.Errorf("on page %d: GetTotalNumber() = %d, want 3", page, got)
		}
		if got := core.GetCurrentPageNumber(); got != page {
			t.Errorf("GetCurrentPageNumber() = %d, want %d", got, page)
		}
	}
}

func TestPDFGenerator_GoToPage(t *testing.T) {
	t.Run("a page of the document becomes the current page", func(t *testing.T) {
		for _, page := range []int{1, 2, 3} {
			core := threePageGenerator(t)
			core.GoToPage(1)

			core.GoToPage(page)

			if err := core.GetError(); err != nil {
				t.Fatalf("GoToPage(%d) error = %v", page, err)
			}
			if got := core.GetCurrentPageNumber(); got != page {
				t.Errorf("GoToPage(%d): current page = %d", page, got)
			}
		}
	})

	for _, page := range []int{0, -1, 4, 9} {
		t.Run(fmt.Sprintf("page %d outside the document is an error", page), func(t *testing.T) {
			core := threePageGenerator(t)
			core.GoToPage(2)

			core.GoToPage(page)

			assertMessage(t, core.GetError(), "GoToPage", fmt.Sprintf("page %d", page), "[1, 3]")
			if got := core.GetCurrentPageNumber(); got != 2 {
				t.Errorf("current page = %d, want 2 (unchanged)", got)
			}
		})
	}
}
