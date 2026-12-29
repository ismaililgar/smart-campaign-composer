package httpapi

import "net/http"

// stop answers with the progress, so that the page shows what is true at once.
func (c *Campaigns) stop(w http.ResponseWriter, r *http.Request) {
	n, ok := id(w, r)
	if !ok {
		return
	}
	// The browser may leave; what it asked for is done or not as a whole.
	ctx, cancel := detached(r)
	defer cancel()
	progress, err := c.store.Stop(ctx, n)
	if err != nil {
		refused(w, err, "Gönderimin durup durmadığı bilinmiyor; kampanyanın durumuna bakın.")
		return
	}
	writeJSON(w, http.StatusOK, progressView(progress))
}
