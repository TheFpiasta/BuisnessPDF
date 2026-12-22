package din5008a

// FitError is a text that does not fit its DIN 5008 field. The text comes from the data the document prints,
// so that data has to change. Message says what does not fit, written for the one who sent the data.
type FitError struct {
	Message string
}

func (e *FitError) Error() string {
	return e.Message
}
