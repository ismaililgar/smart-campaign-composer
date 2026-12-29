package mockllm

// This file holds more ways to say how long someone has been a member.

const since = `(?:uyeligi(?:nin)?|uyelik suresi) `

var (
	olderPattern = pattern(`(?:` + since + `(?P<n>\d+) (?P<u>yil|ay|gun|hafta)(?:(?:dan|den) (?:eski|fazla|uzun)(?: olmus)?|` +
		`(?:i|yi|u) (?:asan|asmis|gecen|gecmis))|kayit olali (?P<n2>\d+) (?P<u2>yil|ay|gun|hafta)(?:dan|den) fazla` +
		`(?: (?:olmus|olan|gecmis))?|kayit olali (?P<n>\d+) (?P<u>yil|ay|gun|hafta)(?:i|yi|u) (?:asan|asmis|gecen|gecmis))` + plural)
	openedPattern = pattern(`(?:` + since + periodBody + ` (?:acilmis|acilan|baslamis|baslayan)|uyeliginin uzerinden (?P<n>\d+) (?P<u>yil|ay|gun|hafta)(?:dan|den) az gecmis(?: olan)?|kayit tarihi ` + periodBody + ` olan)` + plural)
)
