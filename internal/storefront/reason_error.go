package storefront

// reasonError is a rejection that errors.Is its sentinel, and whose message
// is the reason alone, without the sentinel's. A reason worded for the user
// is an *apierror.Error, which the handler answers with as it is.
type reasonError struct{ sentinel, reason error }

func (e reasonError) Error() string   { return e.reason.Error() }
func (e reasonError) Unwrap() []error { return []error{e.sentinel, e.reason} }
