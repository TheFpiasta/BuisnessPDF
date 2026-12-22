# SimpleInvoice
This project is a simple API built in Golang that allows users to create invoice PDFs. It provides a straightforward way to generate professional-looking invoices with customizable features. This project aims to be user-friendly and developer-friendly, with simple and easy-to-understand endpoints.

## How to Run

To run the Invoice PDF Creator API, follow these steps:

1. Install Go Version 1.27.5 or newer from the official webpage [https://go.dev/](https://go.dev/)
2. Clone the repository to your local machine. ```git clone https://github.com/TheFpiasta/SimpleInvoice.git```
3. Run ``go run main.go`` in the terminal from the root directory of the project.
4. The server listens on the listen address from [config/config.go](config/config.go), by default port 10000 on every interface, and serves the endpoints below, for example `http://localhost:10000/invoice`.

## Configuration

All settings (listen address, server timeouts, generation workers and queue size, request body limit, font directory, DIN 5008 debug frames, table header repeated on every page, content text size (10, 11 or 12 pt), allowed logo URLs, logo download timeout and maximum logo size, log level and directory, browser start) are in [config/config.go](config/config.go); [config/types.go](config/types.go) says what each one means.

## Endpoints

Once the application is running, send a POST request with one JSON object as body (Content-Type `application/json`, at most 1 MB by default) to one of these endpoints:

| API endpoint      | Description                    | JSON body                                                                                               |
|-------------------|--------------------------------|---------------------------------------------------------------------------------------------------------|
| /invoice          | to generate a invoice          | [template](pdfType/pdfInvoiceTemplate.json) <br/> [example](pdfType/pdfInvoiceExample.json)             |
| /delivery-node    | to generate a delivery node    | [template](pdfType/pdfDeliveryNoteTemplate.json) <br/> [example](pdfType/pdfDeliveryNoteExample.json)   |
| /attachment/table | to generate a table attachment | [template](pdfType/tableAttachmentTemplate.json) <br/> [example](pdfType/tableAttachmentExample.json)   |

An invoice or delivery note can show a logo: `senderInfo.mimeLogoUrl` is the URL of a JPEG or PNG image, which the service downloads (10 s and 5 MB by default); `senderInfo.mimeLogoScale` from 0 to 1 scales it inside the letterhead, 0 or missing being the full size. The service downloads only URLs that match one of the regular expressions in `Logo.AllowedURLPatterns` of [config/config.go](config/config.go) as a whole, redirects included. The list is empty by default, so no logo is allowed (also not the one of the examples) until a pattern such as `https://cdn\.example\.com/.*` is added; `.*` allows every URL, internal ones included.

The API returns the PDF, or an error message as plain text: 400 for an invalid request (for example an unknown, missing or wrong field, or a logo URL that is not allowed), for a text too long for its DIN 5008 field (info block, sender or receiver address) and for a request body that cannot be read, 413 for a body over the limit, 415 for another Content-Type, 422 if the logo is no supported image (no JPEG or PNG, unreadable or too large), 502 if the logo could not be loaded (504 if its host did not answer in time), 500 with the message "the PDF could not be generated" if generation fails (the cause is only logged) and 503 if the server is busy (every worker busy and the queue full). A request with another method than POST is answered 404.

## Customization

If you would like to contribute to SimpleInvoice, please fork the repository and submit a pull request. Contributions
are always welcome, and we appreciate your help in making SimpleInvoice even better!

## License

SimpleInvoice is released under the MIT license. See 'LICENSE' for more information.
