# SimpleInvoice
This project is a simple API built in Golang that allows users to create invoice PDFs. It provides a straightforward way to generate professional-looking invoices with customizable features. This project aims to be user-friendly and developer-friendly, with simple and easy-to-understand endpoints.

## How to Run

To run the Invoice PDF Creator API, follow these steps:

1. Install Go Version 1.27.5 or newer from the official webpage [https://go.dev/](https://go.dev/)
2. Clone the repository to your local machine. ```git clone https://github.com/TheFpiasta/SimpleInvoice.git```
3. Run ``go run main.go`` in the terminal from the root directory of the project.
4. The server listens on the listen address from [config/config.go](config/config.go), by default port 10000 on every interface, and serves the endpoints below, for example `http://localhost:10000/invoice`.

## Configuration

All settings (listen address, server timeouts, generation workers and queue size, request body limit, font directory, DIN 5008 debug frames, table header repeated on every page, content text size (10, 11 or 12 pt), log level and directory, browser start) are in [config/config.go](config/config.go); [config/types.go](config/types.go) says what each one means.

## Endpoints

Once the application is running, send a POST request with one JSON object as body (Content-Type `application/json`, at most 1 MB by default) to one of these endpoints:

| API endpoint      | Description                    | JSON body                                                                                               |
|-------------------|--------------------------------|---------------------------------------------------------------------------------------------------------|
| /invoice          | to generate a invoice          | [template](pdfType/pdfInvoiceTemplate.json) <br/> [example](pdfType/pdfInvoiceExample.json)             |
| /delivery-node    | to generate a delivery node    | [template](pdfType/pdfDeliveryNoteTemplate.json) <br/> [example](pdfType/pdfDeliveryNoteExample.json)   |
| /attachment/table | to generate a table attachment | [template](pdfType/tableAttachmentTemplate.json) <br/> [example](pdfType/tableAttachmentExample.json)   |

The API returns the PDF, or an error message as plain text: 400 for an invalid request (for example an unknown, missing or wrong field), for a text too long for its DIN 5008 field (info block, sender or receiver address) and for a request body that cannot be read, 413 for a body over the limit, 415 for another Content-Type, 500 with the message "the PDF could not be generated" if generation fails (the cause is only logged) and 503 if the server is busy (every worker busy and the queue full). A request with another method than POST is answered 404.

## Customization

If you would like to contribute to SimpleInvoice, please fork the repository and submit a pull request. Contributions
are always welcome, and we appreciate your help in making SimpleInvoice even better!

## License

SimpleInvoice is released under the MIT license. See 'LICENSE' for more information.
