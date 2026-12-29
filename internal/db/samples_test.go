package db_test

import (
	"reflect"
	"strings"
	"testing"

	"campaign-composer/internal/content"
	"campaign-composer/internal/db"
	"campaign-composer/internal/segment"
)

// Row 14: the people the marketer sees before the approval.
func TestThePreviewShowsThoseWithTheLongestTexts(t *testing.T) {
	texts := content.Texts{SMS: "Merhaba {{first_name}}", Subject: "{{city}} için", Body: "Sayın {{last_name}},\nmerhaba"}
	plain := content.Texts{SMS: "Merhaba", Subject: "Konu", Body: "Metin"}
	ali := namedPerson{first: "Ali", last: "Er", city: "Van"}
	first := namedPerson{first: "Şehrazat Gül", last: "Er", city: "Van"}
	last := namedPerson{first: "Ece", last: "Çağlayanoğulları", city: "Van"}
	city := namedPerson{first: "Can", last: "Öz", city: "Afyonkarahisar"}
	all := namedPerson{first: "Abdurrahman", last: "Karaosmanoğlu", city: "Kahramanmaraş"}
	noSMS := func(p namedPerson) namedPerson { p.noSMS = true; return p }
	noEmail := func(p namedPerson) namedPerson { p.noEmail = true; return p }
	nothing := func(p namedPerson) namedPerson { p.noSMS, p.noEmail = true, true; return p }
	outside := namedPerson{first: strings.Repeat("ğ", 50), last: strings.Repeat("ğ", 50), city: "Muş"}

	aliSample := db.Sample{Name: "Ali Er", SMS: "Merhaba Ali", Subject: "Van için", Body: "Sayın Er,\nmerhaba"}
	firstSample := db.Sample{Name: "Şehrazat Gül Er", SMS: "Merhaba Şehrazat Gül", Subject: "Van için", Body: "Sayın Er,\nmerhaba"}
	lastSample := db.Sample{Name: "Ece Çağlayanoğulları", SMS: "Merhaba Ece", Subject: "Van için", Body: "Sayın Çağlayanoğulları,\nmerhaba"}
	citySample := db.Sample{Name: "Can Öz", SMS: "Merhaba Can", Subject: "Afyonkarahisar için", Body: "Sayın Öz,\nmerhaba"}
	allSample := db.Sample{Name: "Abdurrahman Karaosmanoğlu", SMS: "Merhaba Abdurrahman", Subject: "Kahramanmaraş için", Body: "Sayın Karaosmanoğlu,\nmerhaba"}

	for name, c := range map[string]struct {
		people []namedPerson
		on     content.Channels
		texts  content.Texts
		want   []db.Sample
	}{
		"a different one for each text": {[]namedPerson{ali, ali, city, last, first, outside}, bothChannels, texts,
			[]db.Sample{firstSample, citySample, lastSample}},
		"one has all the longest, filled up from the list": {[]namedPerson{ali, city, last, all}, bothChannels,
			content.Texts{SMS: texts.SMS, Subject: "{{first_name}} için", Body: "Sayın {{first_name}}"}, []db.Sample{
				{Name: "Abdurrahman Karaosmanoğlu", SMS: "Merhaba Abdurrahman", Subject: "Abdurrahman için", Body: "Sayın Abdurrahman"},
				{Name: "Ali Er", SMS: "Merhaba Ali", Subject: "Ali için", Body: "Sayın Ali"},
				{Name: "Can Öz", SMS: "Merhaba Can", Subject: "Can için", Body: "Sayın Can"}}},
		"no variables: always the same ones": {[]namedPerson{first, last, city, ali}, bothChannels, plain, []db.Sample{
			{Name: "Şehrazat Gül Er", SMS: "Merhaba", Subject: "Konu", Body: "Metin"},
			{Name: "Ece Çağlayanoğulları", SMS: "Merhaba", Subject: "Konu", Body: "Metin"},
			{Name: "Can Öz", SMS: "Merhaba", Subject: "Konu", Body: "Metin"}}},
		"two people": {[]namedPerson{ali, all}, bothChannels, texts, []db.Sample{allSample, aliSample}},
		"nobody":     {[]namedPerson{outside, nothing(all)}, bothChannels, texts, nil},
		"permission for one channel": {[]namedPerson{noEmail(ali), noSMS(all), nothing(first)}, bothChannels, texts,
			[]db.Sample{{Name: "Ali Er", SMS: "Merhaba Ali"},
				{Name: "Abdurrahman Karaosmanoğlu", Subject: "Kahramanmaraş için", Body: "Sayın Karaosmanoğlu,\nmerhaba"}}},
		"only SMS on": {[]namedPerson{ali, noSMS(all), first}, content.Channels{SMS: true}, texts,
			[]db.Sample{{Name: "Şehrazat Gül Er", SMS: "Merhaba Şehrazat Gül"}, {Name: "Ali Er", SMS: "Merhaba Ali"}}},
		"only email on": {[]namedPerson{ali, noEmail(first), last, city}, content.Channels{Email: true}, texts,
			[]db.Sample{{Name: "Can Öz", Subject: "Afyonkarahisar için", Body: "Sayın Öz,\nmerhaba"},
				{Name: "Ece Çağlayanoğulları", Subject: "Van için", Body: "Sayın Çağlayanoğulları,\nmerhaba"},
				{Name: "Ali Er", Subject: "Van için", Body: "Sayın Er,\nmerhaba"}}},
		"no text yet": {[]namedPerson{ali, all}, bothChannels, content.Texts{}, nil},
		"an SMS only": {[]namedPerson{ali, noSMS(all)}, bothChannels, content.Texts{SMS: "Merhaba {{first_name}}"},
			[]db.Sample{{Name: "Ali Er", SMS: "Merhaba Ali"}}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.named(t, c.people...)
			rule := allOf(t, cond(segment.City, segment.NotIn, segment.Cities{"Muş"}))
			id := readyCampaign(t, f.store, "a brief", rule).ID
			produce(t, f.store, id, c.texts, "")
			setChannels(t, f.store, id, c.on)
			for range 2 { // it does not change from one look to the next
				if got := preview(t, f.store, id, now).Samples; !reflect.DeepEqual(got, c.want) {
					t.Errorf("samples\n%+v, want\n%+v", got, c.want)
				}
			}
		})
	}
}

// Row 15: an emoji and a Turkish letter are one character each.
func TestALengthCountsLettersAndEmoji(t *testing.T) {
	f := newFixture(t)
	f.named(t, namedPerson{first: "Işıl", last: "Er", city: "Van"}, namedPerson{first: "Ali", last: "Er", city: "Van"})
	id := readyCampaign(t, f.store, "a brief", segment.Everyone()).ID
	for extra, want := range map[int]map[string]int{0: {}, 1: {"sms": 1, "subject": 1, "body": 1}} {
		// "Işıl" is 4 characters.
		texts := content.Texts{
			SMS:     "{{first_name}}" + strings.Repeat("🎉", 100) + strings.Repeat("İ", 56+extra),
			Subject: "{{first_name}}" + strings.Repeat("🎉", 50) + strings.Repeat("ğ", 26+extra),
			Body:    "{{first_name}}" + strings.Repeat("🎉", 1000) + strings.Repeat("ş", 996+extra),
		}
		produce(t, f.store, id, texts, "")
		if got := preview(t, f.store, id, now).TooLong; !reflect.DeepEqual(got, want) {
			t.Errorf("%d over the limit: %v, want %v", extra, got, want)
		}
	}
}
