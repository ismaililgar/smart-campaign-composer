package httpapi

import "net/http"

// stream sends the texts of a campaign to the browser while they are written.
func (c *Campaigns) stream(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNotImplemented)
}
