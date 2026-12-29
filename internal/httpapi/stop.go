package httpapi

import "net/http"

func (c *Campaigns) stop(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNotImplemented)
}
