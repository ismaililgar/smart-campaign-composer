package httpapi

import "net/http"

// setTexts stores the texts the marketer typed.
func (c *Campaigns) setTexts(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNotImplemented)
}
