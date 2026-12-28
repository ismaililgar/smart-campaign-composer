package db_test

import (
	"maps"
	"testing"

	"campaign-composer/internal/db"
)

// Rows 34 and 45: the list names each person with the channel.
func TestAPermissionThatMovesToTheOtherChannelChangesTheList(t *testing.T) {
	for name, c := range map[string]struct {
		people []customer
		change string
	}{
		"one person from SMS to email": {
			[]customer{{noEmail: true}, {}},
			"UPDATE people SET sms_permission = false, email_permission = true WHERE id = 1",
		},
		"two people swap their channel": {
			[]customer{{noEmail: true}, {noSMS: true}},
			"UPDATE people SET sms_permission = NOT sms_permission, email_permission = NOT email_permission",
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, c.people...)
			id := izmirCampaign(t, f, "a brief")
			old := seen(t, f.store, id)
			exec(t, f.pool, c.change)
			if got := preview(t, f.store, id, now).List; got == old.List {
				t.Errorf("the list is still %q", got)
			}
			notApproved(t, f, name, id, old, now, db.ErrListChanged)

			r := approve(t, f.store, id, seen(t, f.store, id))
			want := owed(t, f.pool, []int{1, 2}, bothChannels, personalTexts)
			got := messagesOf(t, f.pool, id)
			if !maps.Equal(got, want) || r.SMS != count(want, "sms") || r.Email != count(want, "email") {
				t.Errorf("receipt %+v, messages %v, want %v", r, got, want)
			}
		})
	}
}
