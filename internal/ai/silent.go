package ai

import "errors"

// ErrSilent is that what answered said nothing: a page of some other
// server, at an address that is not the service's, or a model with no
// words.
var ErrSilent = errors.New("nothing was answered")
