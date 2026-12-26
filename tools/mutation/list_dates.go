package main

// listedDates are the hand written faults of date ranges, the largest order and
// the cart count, in SQL. Those replacing a table keep the statement valid, so
// that only a wrong result can give them away.
var listedDates = []mutant{
	// Date ranges.
	{"a date range excludes its first instant", sqlFile, `at + " >= " + b.arg(r.From.Start())`, `at + " > " + b.arg(r.From.Start())`},
	{"a date range includes the next instant", sqlFile, `at + " < " + b.arg(r.To.AddDays(1)`, `at + " <= " + b.arg(r.To.AddDays(1)`},
	{"a date range excludes its last day", sqlFile, "r.To.AddDays(1).Start()", "r.To.Start()"},
	{"From is ignored", sqlFile, "if r.From != nil {", "if false {"},
	{"To is ignored", sqlFile, "if r.To != nil {", "if false {"},
	{"From and To swapped", sqlFile, "var sql string\n\tif r.From", "r.From, r.To = r.To, r.From\n\tvar sql string\n\tif r.From"},
	{"cart not_in_dates is ignored", sqlFile, "negateIf(c.Operator == segment.NotInDates, added)", "negateIf(false, added)"},
	{"purchase not_in_dates is ignored", sqlFile, "negateIf(c.Operator == segment.NotInDates, ordered)", "negateIf(false, ordered)"},
	{"cart in dates reads orders", sqlFile, `cart_additions c WHERE c.person_id = p.id" +`, `(SELECT person_id, ordered_at AS added_at FROM orders) c WHERE c.person_id = p.id" +`},
	{"purchase in dates reads carts", sqlFile, `orders o WHERE o.person_id = p.id" +`, `(SELECT person_id, added_at AS ordered_at FROM cart_additions) o WHERE o.person_id = p.id" +`},
	{"cart in dates of any person", sqlFile, `cart_additions c WHERE c.person_id = p.id" +`, `cart_additions c WHERE true" +`},
	{"purchase in dates of any person", sqlFile, `orders o WHERE o.person_id = p.id" +`, `orders o WHERE true" +`},
	{"totals ignore the date range", sqlFile, "sql += b.during(at, *c.Dates)", `sql += ""`},

	// Largest order and cart count.
	{"the largest order is the sum", sqlFile, "coalesce(max(o.total_kurus), 0)", "coalesce(sum(o.total_kurus), 0)"},
	{"the largest order is the smallest", sqlFile, "coalesce(max(o.total_kurus), 0)", "coalesce(min(o.total_kurus), 0)"},
	{"no order has no largest one", sqlFile, "coalesce(max(o.total_kurus), 0)", "max(o.total_kurus)"},
	{"the cart count counts orders", sqlFile, `"count(*)", "cart_additions o", "o.added_at"`, `"count(*)", "orders o", "o.ordered_at"`},
	{"cart additions at the same instant count once", sqlFile, `"count(*)", "cart_additions o"`, `"count(DISTINCT o.added_at)", "cart_additions o"`},
}
