package content

// HasLink reports whether s holds what a text of a campaign would count as a
// link or an address.
func HasLink(s string) bool { return len(links(marked.Replace(s))) > 0 }
