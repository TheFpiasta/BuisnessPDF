package pdfType

import (
	"encoding/json"
	"github.com/rs/zerolog"
	"os"
	"strings"
	"testing"
)

func loadExample[T any](t *testing.T, path string) T {
	t.Helper()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var data T
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}

	return data
}

func assertValidation(t *testing.T, err error, wantMessage string) {
	t.Helper()

	if wantMessage == "" {
		if err != nil {
			t.Fatalf("validateData() error = %v, want none", err)
		}
		return
	}
	if err == nil || !strings.HasPrefix(err.Error(), wantMessage) {
		t.Fatalf("validateData() error = %v, want one starting with %q", err, wantMessage)
	}
}

// customMetaData returns count custom info entries, each with a name and a value.
func customMetaData(count int) []CustomMetaDatum {
	data := make([]CustomMetaDatum, count)
	for n := range data {
		data[n] = CustomMetaDatum{Name: "Feld:", Value: "Wert"}
	}

	return data
}

func TestInvoice_validateData(t *testing.T) {
	tests := []struct {
		name        string
		change      func(d *invoiceRequestData)
		wantMessage string // empty means: valid
	}{
		{name: "example is valid", change: func(d *invoiceRequestData) {}},
		{name: "receiver with company only is valid", change: func(d *invoiceRequestData) {
			d.ReceiverAddress.FullForename, d.ReceiverAddress.FullSurname, d.ReceiverAddress.CompanyName = "", "", "Beispiel AG"
		}},
		{name: "negative price for a discount is valid", change: func(d *invoiceRequestData) { d.InvoiceBody.InvoicedItems[1].SinglePrice = -500 }},
		{name: "tax rates 0 and 100 are valid", change: func(d *invoiceRequestData) {
			d.InvoiceBody.InvoicedItems[0].TaxRate, d.InvoiceBody.InvoicedItems[1].TaxRate = 0, 100
		}},
		{name: "7 custom meta entries are valid", change: func(d *invoiceRequestData) { d.InvoiceMeta.CustomMetaData = customMetaData(7) }},
		// whether the entries fit the printed info block is checked while printing, not in the request data
		{name: "8 custom meta entries are valid request data", change: func(d *invoiceRequestData) { d.InvoiceMeta.CustomMetaData = customMetaData(8) }},
		{name: "custom meta entry with an empty value is valid", change: func(d *invoiceRequestData) { d.InvoiceMeta.CustomMetaData[0].Value = "" }},
		{name: "sender without name and company", change: func(d *invoiceRequestData) {
			d.SenderAddress.FullForename, d.SenderAddress.FullSurname, d.SenderAddress.CompanyName = "", "", ""
		}, wantMessage: "senderAddress needs a fullForename, fullSurname or companyName"},
		{name: "receiver without road", change: func(d *invoiceRequestData) { d.ReceiverAddress.Address.Road = "" }, wantMessage: "receiverAddress.address.road must not be empty"},
		{name: "receiver without ZIP code", change: func(d *invoiceRequestData) { d.ReceiverAddress.Address.ZipCode = "" }, wantMessage: "receiverAddress.address.zipCode must not be empty"},
		{name: "receiver without city", change: func(d *invoiceRequestData) { d.ReceiverAddress.Address.CityName = "" }, wantMessage: "receiverAddress.address.cityName must not be empty"},
		{name: "no invoice number", change: func(d *invoiceRequestData) { d.InvoiceMeta.InvoiceNumber = "" }, wantMessage: "invoiceMeta.invoiceNumber must not be empty"},
		{name: "no invoice date", change: func(d *invoiceRequestData) { d.InvoiceMeta.InvoiceDate = "" }, wantMessage: "invoiceMeta.invoiceDate must not be empty"},
		{name: "custom meta entry without name", change: func(d *invoiceRequestData) { d.InvoiceMeta.CustomMetaData[0].Name = "" }, wantMessage: "invoiceMeta.customMetaData[0].name must not be empty"},
		{name: "no items", change: func(d *invoiceRequestData) { d.InvoiceBody.InvoicedItems = nil }, wantMessage: "invoiceBody.invoicedItems must contain at least one item"},
		{name: "item without description", change: func(d *invoiceRequestData) { d.InvoiceBody.InvoicedItems[1].Description = "" }, wantMessage: "invoiceBody.invoicedItems[1].description must not be empty"},
		{name: "item with quantity 0", change: func(d *invoiceRequestData) { d.InvoiceBody.InvoicedItems[0].Quantity = 0 }, wantMessage: "invoiceBody.invoicedItems[0].quantity must be greater than 0, got 0"},
		{name: "item with negative quantity", change: func(d *invoiceRequestData) { d.InvoiceBody.InvoicedItems[0].Quantity = -1.5 }, wantMessage: "invoiceBody.invoicedItems[0].quantity must be greater than 0, got -1.5"},
		{name: "item with tax rate 101", change: func(d *invoiceRequestData) { d.InvoiceBody.InvoicedItems[1].TaxRate = 101 }, wantMessage: "invoiceBody.invoicedItems[1].taxRate must be between 0 and 100, got 101"},
		{name: "item with negative tax rate", change: func(d *invoiceRequestData) { d.InvoiceBody.InvoicedItems[0].TaxRate = -1 }, wantMessage: "invoiceBody.invoicedItems[0].taxRate must be between 0 and 100, got -1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger := zerolog.Nop()
			invoice := NewInvoice(&logger)
			invoice.data = loadExample[invoiceRequestData](t, "pdfInvoiceExample.json")
			tt.change(&invoice.data)

			assertValidation(t, invoice.validateData(), tt.wantMessage)
		})
	}
}

func TestDeliveryNode_validateData(t *testing.T) {
	tests := []struct {
		name        string
		change      func(d *deliveryNodeRequestData)
		wantMessage string // empty means: valid
	}{
		{name: "example is valid", change: func(d *deliveryNodeRequestData) {}},
		{name: "decimal quantity is valid", change: func(d *deliveryNodeRequestData) { d.DeliveryItems[0].Quantity = 0.5 }},
		{name: "sender without name and company", change: func(d *deliveryNodeRequestData) {
			d.SenderAddress.FullForename, d.SenderAddress.FullSurname, d.SenderAddress.CompanyName = "", "", ""
		}, wantMessage: "senderAddress needs a fullForename, fullSurname or companyName"},
		{name: "receiver without city", change: func(d *deliveryNodeRequestData) { d.ReceiverAddress.Address.CityName = "" }, wantMessage: "receiverAddress.address.cityName must not be empty"},
		{name: "no delivery note number", change: func(d *deliveryNodeRequestData) { d.DeliveryMeta.DeliveryNodeNumber = "" }, wantMessage: "deliveryMeta.deliveryNodeNumber must not be empty"},
		{name: "no delivery date", change: func(d *deliveryNodeRequestData) { d.DeliveryMeta.DeliveryDate = "" }, wantMessage: "deliveryMeta.deliveryDate must not be empty"},
		{name: "no items", change: func(d *deliveryNodeRequestData) { d.DeliveryItems = nil }, wantMessage: "deliveryItems must contain at least one item"},
		{name: "item without description", change: func(d *deliveryNodeRequestData) { d.DeliveryItems[1].Description = "" }, wantMessage: "deliveryItems[1].description must not be empty"},
		{name: "item with quantity 0", change: func(d *deliveryNodeRequestData) { d.DeliveryItems[0].Quantity = 0 }, wantMessage: "deliveryItems[0].quantity must be greater than 0, got 0"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger := zerolog.Nop()
			deliveryNote := NewDeliveryNode(&logger)
			deliveryNote.data = loadExample[deliveryNodeRequestData](t, "pdfDeliveryNoteExample.json")
			tt.change(&deliveryNote.data)

			assertValidation(t, deliveryNote.validateData(), tt.wantMessage)
		})
	}
}
