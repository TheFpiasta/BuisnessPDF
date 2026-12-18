package pdfType

import (
	"github.com/rs/zerolog"
	"testing"
)

func TestTableAttachment_validateData(t *testing.T) {
	threeColumns := []float64{25, 25, 50}
	header3 := []string{"Datum", "Stunden", "Tätigkeit"}
	row3 := []string{"01.02.2023", "8", "Entwicklung"}

	tests := []struct {
		name    string
		data    tableAttachmentRequestData
		wantErr bool
	}{
		{
			name:    "valid table with header and two rows is accepted",
			data:    tableAttachmentRequestData{ColumnPercentages: threeColumns, TableHeader: header3, TableData: [][]string{row3, row3}},
			wantErr: false,
		},
		{
			name:    "more rows than columns are accepted",
			data:    tableAttachmentRequestData{ColumnPercentages: threeColumns, TableHeader: header3, TableData: [][]string{row3, row3, row3, row3, row3}},
			wantErr: false,
		},
		{
			name:    "table without rows is accepted",
			data:    tableAttachmentRequestData{ColumnPercentages: threeColumns, TableHeader: header3, TableData: [][]string{}},
			wantErr: false,
		},
		{
			name:    "single column of 100 percent is accepted",
			data:    tableAttachmentRequestData{ColumnPercentages: []float64{100}, TableHeader: []string{"a"}, TableData: [][]string{{"b"}}},
			wantErr: false,
		},
		{
			name:    "percentages summing to 99.99 (3 x 33.33) are accepted",
			data:    tableAttachmentRequestData{ColumnPercentages: []float64{33.33, 33.33, 33.33}, TableHeader: header3, TableData: [][]string{row3}},
			wantErr: false,
		},
		{
			name:    "percentages summing to 100.05 are accepted",
			data:    tableAttachmentRequestData{ColumnPercentages: []float64{25, 25, 50.05}, TableHeader: header3, TableData: [][]string{row3}},
			wantErr: false,
		},
		{
			name:    "percentages summing to 99.8 are rejected",
			data:    tableAttachmentRequestData{ColumnPercentages: []float64{25, 25, 49.8}, TableHeader: header3, TableData: [][]string{row3}},
			wantErr: true,
		},
		{
			name:    "percentages summing to 100.2 are rejected",
			data:    tableAttachmentRequestData{ColumnPercentages: []float64{25, 25, 50.2}, TableHeader: header3, TableData: [][]string{row3}},
			wantErr: true,
		},
		{
			name:    "percentages summing to 90 are rejected",
			data:    tableAttachmentRequestData{ColumnPercentages: []float64{25, 25, 40}, TableHeader: header3, TableData: [][]string{row3}},
			wantErr: true,
		},
		{
			name:    "a zero percentage column is rejected",
			data:    tableAttachmentRequestData{ColumnPercentages: []float64{0, 50, 50}, TableHeader: header3, TableData: [][]string{row3}},
			wantErr: true,
		},
		{
			name:    "a negative percentage column is rejected even if the sum is 100",
			data:    tableAttachmentRequestData{ColumnPercentages: []float64{150, -50}, TableHeader: []string{"a", "b"}, TableData: [][]string{{"c", "d"}}},
			wantErr: true,
		},
		{
			name:    "empty request data is rejected",
			data:    tableAttachmentRequestData{},
			wantErr: true,
		},
		{
			name:    "header with fewer cells than columns is rejected",
			data:    tableAttachmentRequestData{ColumnPercentages: threeColumns, TableHeader: []string{"a", "b"}, TableData: [][]string{row3}},
			wantErr: true,
		},
		{
			name:    "header with more cells than columns is rejected",
			data:    tableAttachmentRequestData{ColumnPercentages: threeColumns, TableHeader: []string{"a", "b", "c", "d"}, TableData: [][]string{row3}},
			wantErr: true,
		},
		{
			name:    "row with more cells than columns is rejected",
			data:    tableAttachmentRequestData{ColumnPercentages: threeColumns, TableHeader: header3, TableData: [][]string{{"a", "b", "c", "d"}}},
			wantErr: true,
		},
		{
			name:    "row with fewer cells than columns is rejected",
			data:    tableAttachmentRequestData{ColumnPercentages: threeColumns, TableHeader: header3, TableData: [][]string{{"a", "b"}}},
			wantErr: true,
		},
		{
			name:    "a wrong row after valid rows is rejected",
			data:    tableAttachmentRequestData{ColumnPercentages: threeColumns, TableHeader: header3, TableData: [][]string{row3, row3, {"a"}}},
			wantErr: true,
		},
	}

	logger := zerolog.Nop()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			attachment := NewTableAttachment(&logger)
			attachment.data = tt.data

			err := attachment.validateData()

			if (err != nil) != tt.wantErr {
				t.Errorf("validateData() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
