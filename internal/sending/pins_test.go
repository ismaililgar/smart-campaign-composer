package sending_test

import (
	"net/http"
	"strconv"
	"testing"
	"time"
)

// From the blind check: a question that is redirected is still one request, and
// a redirect is no answer. Following it would send a request without a slot.
func TestAQuestionFollowsNoRedirect(t *testing.T) {
	t.Parallel()
	for _, status := range []int{301, 302, 303, 307, 308} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, 1)
			w.campaign(1, 1, one)
			w.history("true", unanswered(minutes10))
			w.exec("UPDATE people SET sms_permission = false")
			d := open(t, asked(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Has("again") {
					reply(200, saysAccepted)(rw, r)
					return
				}
				http.Redirect(rw, r, r.URL.Path+"?again", status)
			}), accepted))
			r := w.send(d.url)
			r.until("a question and its end", func() bool { return questions(d) > 0 && w.ended(1) > 0 })
			time.Sleep(300 * time.Millisecond)
			if got, n := w.states(), questions(d); got != "sending 1" || n != 1 {
				t.Errorf("%s after %d requests, want sending 1 after 1", got, n)
			}
		})
	}
}

// A question counts for the limit, so it may not leave on a late slot either.
// The first check takes 500 ms and finds no permission: a question. The
// permission comes back meanwhile, and only a second check can see it.
func TestAQuestionDoesNotLeaveOnALateSlot(t *testing.T) {
	t.Parallel()
	w := newWorld(t, 1)
	w.campaign(1, 1, one)
	w.history("true", unanswered(minutes10))
	w.exec("UPDATE people SET sms_permission = false")
	w.exec(`CREATE SEQUENCE checks;
		CREATE FUNCTION slow_once() RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER AS $$
		BEGIN
			IF nextval('public.checks') = 1 THEN PERFORM pg_sleep(0.5); END IF;
			RETURN true;
		END $$;
		ALTER TABLE people ENABLE ROW LEVEL SECURITY;
		CREATE POLICY slowly ON people TO campaign_worker USING (slow_once())`)
	d := open(t, asked(reply(200, saysAccepted), accepted))
	r := w.send(d.url)
	r.until("the first check", func() bool { return w.text("SELECT is_called FROM checks") == "true" })
	w.exec("UPDATE people SET sms_permission = true")
	r.until("sent", func() bool { return w.states() == "sent 1" })
	if n, q := postCount(d), questions(d); n != 1 || q != 0 {
		t.Errorf("%d messages and %d questions, want 1 and 0: the question left on the late slot", n, q)
	}
}
