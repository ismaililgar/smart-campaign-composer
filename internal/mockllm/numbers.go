package mockllm

// This file reads numbers written as words, and periods of time.

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var numberWords = map[string]int{"bir": 1, "iki": 2, "uc": 3, "dort": 4, "bes": 5, "alti": 6, "yedi": 7,
	"sekiz": 8, "dokuz": 9, "on": 10, "yirmi": 20, "otuz": 30, "kirk": 40, "elli": 50, "altmis": 60,
	"yetmis": 70, "seksen": 80, "doksan": 90}

var digitsOnly = regexp.MustCompile(`^[0-9]{1,9}$`)

// numbers writes every number that is written in words as one word of digits.
func numbers(words []token) []token {
	at := func(i int) string {
		if i < 0 || i >= len(words) {
			return ""
		}
		return words[i].f
	}
	var out []token
	for i := 0; i < len(words); {
		total, part, j := 0, 0, i
	number:
		for ; j < len(words) && total < 1_000_000_000; j++ {
			switch w := words[j].f; {
			case w == "alti" && (strings.HasPrefix(at(j-1), "tl") || strings.HasPrefix(at(j-1), "lira")):
				break number // "1.000 TL altı" is under, not six
			case numberWords[w] > 0:
				v := numberWords[w]
				if !(part == 0 || v < 100 && part%100 == 0 || v < 10 && part%10 == 0) {
					break number // two numbers in a row
				}
				part += v
			case w == "yuz" && part < 10:
				part = max(part, 1) * 100
			case w == "bin" || w == "milyon":
				scale := 1000
				if w == "milyon" {
					scale = 1_000_000
				}
				total, part = total+max(part, 1)*scale, 0
			case j == i && digitsOnly.MatchString(w) && (at(j+1) == "bin" || at(j+1) == "milyon"):
				part, _ = strconv.Atoi(w)
			default:
				break number
			}
		}
		// "bir" alone is mostly the article.
		counted := slices.Contains([]string{"az", "fazla", "tam", "sadece", "yalnizca"}, at(i-1)) &&
			(strings.HasPrefix(at(j), "siparis") || strings.HasPrefix(at(j), "alisveris"))
		article := j == i+1 && at(i) == "bir" && !counted && !unitAhead.MatchString(at(j))
		if j == i || article {
			out = append(out, words[i])
			i++
			continue
		}
		out = append(out, token{strconv.Itoa(total + part), words[i].from, words[j-1].to})
		i = j
	}
	return out
}

var unitAhead = regexp.MustCompile(`^(gun|hafta|ay|yil|sene|kez|defa)`)

// periodBody is "son 2 haftada" or "6 aydır".
const periodBody = `(?:son (?P<half>yarim (?:yil|sene))(?:da|dir)?|(?:son|gectigimiz) (?P<n>\d+) (?P<u>gun|hafta|ay|yil|sene|saat)(?:de|da|te|ta|dir|dur|du)?` +
	`(?: (?:icinde|icerisinde|boyunca|zarfinda))?|(?P<n2>\d+) (?P<u2>gun|hafta|ay|yil|sene)(?:dir|dur))`

var unitDays = map[string]int{"gun": 1, "hafta": 7, "ay": 30, "yil": 365, "sene": 365}

const maxDays = 3650

// inDays is n of unit as days; ok is false outside the limits of a rule.
func inDays(n, unit string) (days int, ok bool) {
	i, err := strconv.Atoi(n)
	if err != nil || i < 1 || i > 24*maxDays {
		return 0, false
	}
	if unit == "saat" {
		return i / 24, i%24 == 0 && i/24 <= maxDays
	}
	days = i * unitDays[unit]
	if unit == "ay" && (i == 12 || i == 24) { // said for a year or two
		days = i / 12 * unitDays["yil"]
	}
	return days, days <= maxDays
}

// period is the number of days of a match; 0 if it names none.
func period(m found) (days int, ok bool) {
	n, unit := m.groups["n"]+m.groups["n2"], m.groups["u"]+m.groups["u2"]
	if m.groups["half"] != "" {
		return 180, true
	}
	if unit == "" {
		return 0, true
	}
	return inDays(n, unit)
}
