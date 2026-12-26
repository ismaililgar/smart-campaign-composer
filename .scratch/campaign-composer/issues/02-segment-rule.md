# 02: Segment rule

**What to build:** A segment rule made of nested AND/OR conditions is validated, turned into readable Turkish conditions, and the number of people it matches is computed. There is no Claude in this step.

**Blocked by:** 01 (Skeleton)

**Status:** done

- [x] The rule domain does not depend on Claude, HTTP or database code
- [x] Nine fields are supported: city, cart addition and purchase (in the last N days or between two dates), purchase after the last cart addition, number of cart additions, total number of orders, total spending, largest single order, registration date
- [x] At most 3 levels and 20 conditions; an empty group, an unknown field, and an operator or value that does not suit the field are rejected. The error says where the faulty condition is
- [x] The query is built with parameters; no value of the rule is added to the SQL text, and this is tested
- [x] The permission filter is applied by the backend for each channel, independently of the rule
- [x] The number of people is returned per channel and as a total of distinct people
- [x] Boundary cases are tested: the exact 30th day, the exact threshold amount, someone without orders
- [x] Someone who bought 20 days ago and added to the cart 5 days ago gives different results under two different readings
- [x] A rule without conditions is valid and is marked "everyone"

## Design

**Status:** approved by the user (2026-12-26). 4 and 5 changed after the user's objection.

**Packages**

| Package | Responsibility |
|---|---|
| `internal/segment` (new) | Rule tree, validation, Turkish description. Apart from the standard library it imports only `person` (list of provinces) and `calendar`. It knows no JSON; the LLM and storage formats belong to 03. |
| `internal/calendar` (new) | Calendar day in Türkiye. `Date` and `Today`, which are in `seed` today, move here; `seed` keeps the same names as aliases, and its tests and fingerprint do not change. |
| `internal/db` | Turns the validated rule into SQL, adds the permission filter, counts. |

**Structure**

```go
type Node interface{ /* only Group and Condition */ }
type Group struct { Connective Connective; Children []Node } // And | Or
type Condition struct { Field Field; Operator Operator; Value Value; LastDays *int }
// Value: Cities, Number, calendar.Date or nil. LastDays: only order_count and total_spent; nil = all time

func New(root Group) (Rule, error) // error: Violations; each one {Path []int, Code, Message}
func Everyone() Rule
func (Rule) IsEveryone() bool
func (Rule) Describe() Description // {Text, Children}

func (s *Store) CountRecipients(ctx, rule segment.Rule, now time.Time) (RecipientCounts, error)
// {Selected, Reachable {SMS, Email, Total}; Everyone bool}
```

- The inside of `Rule` is closed to the outside and holds a copy of the input: a tree that was not validated, or was changed afterwards, cannot reach the SQL.
- "Everyone" is built only with `Everyone()`. An empty group is an error; an uninitialized `Rule{}` gives an error when counted and does not become everyone.
- Validation does not stop at the first error; it returns all of them. `Path` holds the child positions from the root (`[1 0]`: the first child of the second child); 03 turns it into the LLM's item identifier.
- The root is always a group and is level 1. At most 3 groups are nested; conditions do not count as a level. A group with one child is valid.

**Fields**

| Field | Operators | Value |
|---|---|---|
| `city` | `in`, `not_in` | 1-81 provinces, spelled as in the list, without repeats |
| `cart_added` | `in_last_days`, `not_in_last_days`; `in_dates`, `not_in_dates`; `ever`, `never` | 1-3650 days; `DateRange`; none |
| `purchased` | `in_last_days`, `not_in_last_days`; `in_dates`, `not_in_dates` | 1-3650 days; `DateRange` |
| `purchased_after_last_cart` | `yes`, `no` | none |
| `order_count` | `gt`, `gte`, `lt`, `lte`, `eq` | 0-1,000,000; optional period: last 1-3650 days or `DateRange` |
| `cart_count` | same as `order_count` | same as `order_count` |
| `total_spent` | `gt`, `gte`, `lt`, `lte`, `eq` | 0-10,000,000,000 cents (100 million TL); optional period: last 1-3650 days or `DateRange` |
| `largest_order` | same as `total_spent` | same as `total_spent` |
| `registered` | `on_or_after`, `on_or_before`, `in_last_days`, `not_in_last_days` | a real date between 2000 and 2100, or 1-3650 days |

**Meanings**

1. **The last N days are calendar days (Türkiye time):** today and the previous N days. The exact 30th day is included whatever its time; the 31st is not. *Alternative:* N × 24 hours back from now; the same person would move in and out of the segment during a day.
2. **`not_in_last_days` is the exact opposite:** someone who never bought anything matches "did not purchase in the last 30 days".
3. **`purchased_after_last_cart` matches neither `yes` nor `no` for someone who never added to the cart.** Otherwise people who never had a cart would enter the "added to the cart but did not buy" segment. The order must be strictly later than the cart addition; the same instant does not count.
4. **The number of orders and spending take an optional period:** "spent at least 500,000 TL in the last 30 days" is a single condition. Without a period all time is counted, and the description clearly says "Tüm zamanlarda" (over all time). The day boundary of the period is the same as in decision 1. For someone with no order in the period both are 0. Whether to ask when the brief gives no period belongs to 04.
5. **A rule that covers everyone is not rejected but recognized by its result and marked.** `Reachable` is all people who permit at least one channel. `Everyone` is true if the rule has no conditions, or if the selected total equals the reachable total (and is not 0). "At least 0 orders", all 81 provinces and "A OR not A" thus get the same warning; the wording of the rule does not matter. A rule that selects almost everyone (such as 80 provinces) is not marked, but the screen can show both numbers together: "4,950 of 5,000 people". `lt 0` is valid too; it selects nobody, and 08 does not allow an empty list to be approved anyway.
6. **`Selected.Total` is the distinct people who match the rule and permit at least one channel.** Someone who matches the rule but has no permission at all is in none of the numbers. If a channel is turned off (04, 07), the number of the other channel is the total; no new query is needed.
7. **The registration date also takes relative days** ("registered in the last 90 days"). `DECISIONS.md` said only "registration date"; the relative option is an addition of this design.
8. **3 levels means at most 3 nested groups** (see Structure).

**SQL:** Fixed pieces of SQL are joined with `$n`; all cities, numbers, amounts and dates are parameters. Day boundaries are computed in Go from `now`; the database clock is not used. Cart additions and orders are read with a subquery instead of a `JOIN`, so rows do not multiply and inflate spending. All numbers come from one query. The code that produces the rule and the permission condition is separate; 08 builds the recipient list with the same code.

**Out of scope:** HTTP endpoint, screen, JSON (03); storing the recipient list (08).

## Test scope

**Status:** approved by the user (2026-12-26). "K": position of the acceptance criterion, "T": number of the meaning above. The counting tests run with a real PostgreSQL; `now` is fixed in the test. Expected texts are quoted in Turkish, as the marketer sees them.

**Validation (`internal/segment`)**

| # | Case | Expected | Basis |
|---|---|---|---|
| 1 | Every field with every allowed operator and a valid value; `order_count` and `total_spent` with and without a period | Accepted | K2 |
| 2 | 3 nested groups; 4 nested groups | Accepted; rejected, `Path` points to the group at level 4 | K3 |
| 3 | 20 conditions spread over groups; 21 conditions | Accepted; rejected | K3 |
| 4 | Empty root; empty group inside; unknown connective; `nil` item | Rejected, correct `Path` | K3 |
| 5 | Unknown field; operator of another field (`city` + `gte`); unknown operator | Rejected, correct `Path` | K3 |
| 6 | Value type that does not suit the field; missing value; value given with `yes`/`no` | Rejected, correct `Path` | K3 |
| 7 | City: empty list, province not on the list, `istanbul`, repeated province | Rejected | K3 |
| 8 | Number limits: days and period 0, 1, 3650, 3651; number and amount -1, upper limit, upper limit + 1 | Only those in range accepted | K3 |
| 9 | Date: 30 February, 29 February 2028, 1999, 2000, 2100, 2101 | Only real dates in range accepted | K3 |
| 10 | A period on a field that takes none (`city`, `purchased`) | Rejected, correct `Path` | T4 |
| 11 | Two faulty conditions in different branches | Both errors returned with their own `Path` | K3 |
| 12 | Changing the input tree after `New` | The rule does not change | Design |
| 13 | `Everyone()`; a rule with conditions | `IsEveryone` true; false | K9 |
| 14 | The imports of `internal/segment` | Only the standard library (except `net/http` and `database/sql`), `person`, `calendar` | K1 (pinning) |

**Turkish description (`internal/segment`)**

| # | Case | Expected | Basis |
|---|---|---|---|
| 15 | `city` `in` / `not_in` | "Şehir: İstanbul veya Ankara" / "Şehir şunlardan biri değil: İstanbul, Ankara" | K2 |
| 16 | `cart_added`, `purchased`, 30 days | "Son 30 günde sepete ürün ekledi" / "... eklemedi"; "Son 30 günde alışveriş yaptı" / "... yapmadı" | K2 |
| 17 | `purchased_after_last_cart` | "Son sepete eklemesinden sonra alışveriş yaptı" / "Sepete ürün ekledi ama son eklemesinden sonra alışveriş yapmadı" | K2, T3 |
| 18 | `order_count` 3, five operators | "Tüm zamanlarda sipariş sayısı: 3 adetten fazla", "en az 3 adet", "3 adetten az", "en fazla 3 adet", "tam 3 adet" (all with the same beginning); with a 30-day period the beginning is "Son 30 günde sipariş sayısı:" | K2, T4 |
| 19 | `total_spent` 123,456 cents; 500,000 cents | "Tüm zamanlarda harcama: en az 1.234,56 TL"; "... 5.000,00 TL"; "1.234,56 TL'den fazla" / "TL'den az", the others follow the pattern of 18; with a period "Son 30 günde harcama:" | K2, T4 |
| 20 | `registered` | "Kayıt tarihi: 1 Ocak 2026 veya sonrası" / "... veya öncesi"; "Son 90 günde kayıt oldu" / "... olmadı" | K2 |
| 21 | Nested groups | "Tümü sağlanmalı" (AND) and "En az biri sağlanmalı" (OR); children in order and with the same nesting | K2 |
| 22 | `Everyone()` | "Herkes" | K9 |

**Counting (`internal/db`)**

| # | Case | Expected | Basis |
|---|---|---|---|
| 23 | `cart_added`, `purchased`, `registered`, last 30 days: today; the first instant of the 30th day (00:00); 1 second before it | Matches; matches; does not match. `not_in_last_days` is the opposite for all | K7, T1 |
| 24 | `now` is 00:30 in Türkiye, still the previous day in UTC | The day is computed in Türkiye time | T1 |
| 25 | Exact threshold amount, 1 cent below, 1 cent above; five operators | At the exact threshold only `gte`, `lte`, `eq` match; the others accordingly | K7 |
| 26 | Exact threshold number of orders, 1 fewer, 1 more; five operators | Same as 25 | K7 |
| 27 | Someone with two orders and three cart additions | Spending is the sum of the two orders, number of orders 2 | K2 |
| 28 | Someone without orders | `order_count eq 0`, `total_spent lt 1` (with and without a period), `purchased not_in_last_days` match; `purchased in_last_days`, `order_count gt 0` do not | K7, T2, T4 |
| 29 | Purchase 20 days ago, cart 5 days ago. (a) cart in the last 30 days AND no purchase in the last 30 days; (b) cart in the last 30 days AND no purchase after the last cart | (a) does not match, (b) matches | K8 |
| 30 | `purchased_after_last_cart`: order after the cart; order at the same instant; order between two cart additions; no cart but an order | `yes`; `no`; `no`; neither | T3 |
| 31 | `city` `in` and `not_in` | Only provinces on the list / not on the list | K2 |
| 32 | `registered` `on_or_after` and `on_or_before`: first and last second of the day, the day before and the day after | The given day is included in both | K2 |
| 33 | A AND (B OR C) versus (A AND B) OR C; someone who matches only C | Does not match the first, matches the second | K2 |
| 34 | One person for each of the four permission combinations; both a rule with conditions and `Everyone()` | `Selected`: SMS 2, email 2, total 3 | K5, K6, T6 |
| 35 | An OR rule with one side matching a person without permission | The person without permission is not counted | K5 |
| 36 | Two rules with all fields, the same structure and different values; the SQL that runs is captured with a `pgx` tracer | The SQL texts are identical, the values only in parameters | K4 |
| 37 | `Rule{}` | Error; no number returned | Design |
| 38 | Someone who spent 300,000 TL in the last 30 days and 300,000 TL 60 days ago; threshold at least 500,000 TL | Matches over all time, not in the last 30 days | T4 |
| 39 | Number of orders and spending with a period: an order at the first instant of the 30th day; one 1 second before | Included; not included | K7, T1, T4 |
| 40 | `Everyone()`; `order_count gte 0`; all 81 provinces; "purchased in the last 30 days OR did not" | `Everyone` true for all | K9, T5 |
| 41 | A rule that selects all reachable people but one; a rule that leaves out only people without permission | `Everyone` false; true. `Reachable` is the same in both | T5 |
| 42 | A rule with conditions when nobody is reachable; `Everyone()` | `Everyone` false; true | T5, K9 |

**Added in review** (approved by the user, 2026-12-26)

| # | Case | Expected | Basis |
|---|---|---|---|
| 43 | 1 person permitting only SMS, 2 permitting only email; both a rule with conditions and `Everyone()` | `Selected` and `Reachable`: SMS 1, email 2, total 3 | K5, K6 (pinning) |
| 44 | Changing the city, the period and a condition in the tree returned by `Root()` | The rule does not change | Design (pinning) |

**Cart condition without a time** (approved by the user, 2026-12-26): the operators `ever` and `never`, without a value, are added to `cart_added`.

| # | Case | Expected | Basis |
|---|---|---|---|
| 45 | `cart_added` `in_last_days` and `not_in_last_days` without a number of days | Rejected, correct `Path`; does not silently become all time | K3 (pinning) |
| 46 | `cart_added` `ever` / `never`: without a value; with a value; with a period; on another field | Accepted; the other three rejected | The user's review finding, K3 |
| 47 | Description | "Daha önce sepete ürün ekledi" / "Sepete hiç ürün eklemedi" | K2 |
| 48 | Counting: someone who added to the cart 400 days ago; someone who never did | `ever` matches only the first, `never` only the second; the first does not match "added to the cart in the last 30 days" | The user's review finding |

**Gaps shown by the mutation trial** (approved by the user, 2026-12-26; 54 is a separate comparison test with a fixed seed)

| # | Case | Expected | Basis |
|---|---|---|---|
| 49 | Each of the 7 fields with all operators (`ever`, `never` included) | Only the pairs in the Fields table are accepted; all others rejected, correct `Path` | K2, K3 |
| 50 | `cart_added`, `purchased`, `registered`: last 1, 7, 45, 400 and 3650 days; both sides of the boundary, two operators | For every N the boundary is as in decision 1 | K2, T1 |
| 51 | Number of orders and spending with a period: 1, 7, 90 and 400 days; both sides of the boundary | The same boundary as 50 | T4 |
| 52 | Two people, one with a purchase and cart history, one without; every operator of the cart, purchase, number of orders and spending fields. They permit different channels, so the count shows who was selected | Each person is judged only by their own history | K2 |
| 53 | Periods other than 30 (7, 365) and the names of the twelve months in the description | Correct number and month | K2 |
| 54 | 200 nested rules generated with a fixed seed from all fields and operators; with the people of the seed data | The selection of the SQL equals the independent Go computation in the test. The test fails if a field-operator pair is never tried; a failing rule is printed | K2, K5, K6 |

**Date range, single order amount and number of cart additions** (approved by the user, 2026-12-26)

- `DateRange {From, To}`: both ends are included; one end can be left empty ("since 1 November").
- `cart_added` and `purchased`: operators `in_dates`, `not_in_dates`, with a `DateRange` value. `not_in_dates` is the exact opposite (like T2).
- Fields that take a period accept `Dates *DateRange` instead of `LastDays`; both together are rejected.
- New field `largest_order`: the person's single order with the largest amount. The same operators, limits and period as `total_spent`; 0 for someone without orders. "At least 1,000 TL at once" = `largest_order gte`.
- New field `cart_count`: how many times the person added to the cart. The same operators, limits and period as `order_count`.

| # | Case | Expected | Basis |
|---|---|---|---|
| 55 | `cart_added`, `purchased` `in_dates` 1-30 November: first instant of the first day, last second of the last day, one second before, the day after; a one-day range; only `From`; only `To`; someone without events | Both ends included; `not_in_dates` is the opposite for all | User decision |
| 56 | `From` > `To`; both ends empty; 30 February; 1999; wrong value type; `LastDays` and `Dates` together; `Dates` on a field that takes no period | Rejected, correct `Path` | K3 |
| 57 | A `Dates` period on the number of orders, spending and largest order | Only orders in the range are counted | User decision |
| 58 | `largest_order`: someone with orders of 600 TL + 500 TL, threshold 1,000 TL; exact threshold, 1 cent below and above, five operators; someone without orders | `total_spent` matches, `largest_order` does not; at the threshold like 25; 0 without orders | User decision |
| 59 | `cart_count`: 2, 3, 4 additions with threshold 3, five operators; someone who never added; someone who also has orders; two kinds of period | Like 26; 0; orders do not multiply the count | User decision |
| 60 | Descriptions | "1 Kasım 2025 - 30 Kasım 2025 arasında alışveriş yaptı"; "1 Kasım 2025 veya sonrasında ..."; "30 Kasım 2025 veya öncesinde ..."; "Tüm zamanlarda en yüksek tek sipariş: en az 1.000,00 TL"; "Tüm zamanlarda sepete ekleme sayısı: en az 3 kez" | K2 |
| 61 | The new pairs in the table of 49 and in the mutation list | All are tried, no fault goes uncaught | User decision |
| 62 | Two people who both have a history, `purchased_after_last_cart`. (a) A: cart 10 days ago, no order; B: cart 8, order 5 days ago. (b) the same, with A's cart 1 day ago | In both, `yes` only B, `no` only A | 61 (two gaps found by the mutation run) |
| 63 | Changing the ends of `DateRange` and `Dates` afterwards, in the tree given to `New` or returned by `Root()` | The rule does not change | 12 and 44 applied to the new values |

**Protection of the validated rule** (approved by the user, 2026-12-26; all three are pinning tests)

| # | Case | Expected | Basis |
|---|---|---|---|
| 65 | A group that contains itself, given to `New` | Rejected with `too_deep`; no crash | K3 |
| 66 | For every allowed field-operator pair, with every kind of period: the tree given to `New`, the tree inside the rule and the trees returned by `Root()` are compared in memory | No slice or pointer is shared. A slice or pointer added to a condition later and forgotten in `clone` makes the test fail | 12, 44 and 63 for every value |
| 67 | Many goroutines read the same rule at the same time (`Root()`, `Describe()`, `IsEveryone()`), and each changes its own `Root()` copy | No goroutine sees the change of another; the rule does not change | 44 |

**Calendar (`internal/calendar`):** the moved code is protected by the seed's existing tests; those tests and the fingerprint do not change.

**Deliberately not tested:** the full text of error messages (`Code` and `Path` are tested), query speed, the JSON form of the rule.

## Comments

**Design review (2026-12-26)**

- **Spending and number of orders with a period:** The AI designed both over all time only. The user asked whether an audience that "spent 500 thousand TL in the last month" could be targeted; it turned out that it could not. The AI proposed an optional period (`3d17d7e`).
- **A condition that covers everyone:** The AI proposed rejecting conditions such as `gte 0` and leaving 81 provinces as a limitation. The user did not accept: this makes the process depend too much on the marketer's wording, and everyone may really be the intention; instead of rejecting, the user asked to go on while stating that it will be a large send, and to consider the case of 81 provinces too. The AI proposed recognizing it by the result, which covers both (`3d17d7e`).

**Agent review (2026-12-26)**

- **Two test gaps found by the main session (AI):** 11 faults were planted in the production code on purpose; the tests missed two. The code was correct in both places, and the subagent added pinning tests. The user took both into the scope.
  - 43: the test fails if the SMS and email numbers are swapped; in test 34 the two expected numbers were equal (`3feed14`).
  - 44: changing the tree returned by `Root()` does not change the rule (`69be919`).
- **Addition to the design:** `Rule.Root() (Group, bool)`. `internal/db` reads the closed tree with it; it returns a copy, and `false` for `Rule{}`.
- **Verification:** All 32 `Red-Test` commits failed with the expected assertion in a separate copy and passed with the code that followed. There is no `Test-Change-Approved` line. The counts of six rules on the seed of 5,000 people equaled an independent Go computation (temporary test, not committed).
- **The user's priority:** The user asked for the scope of 43 and 44 to be explained in detail and stated that it is very important that a validated rule cannot be changed from outside. The AI then stated the boundary explicitly: the protection holds for the `Rule` in memory. A rule read from the database or another source must go through `segment.New` again; the AI proposed adding this to 03 as an acceptance criterion. The user approved, and it was added to 03.

**User review (2026-12-26)**

- **Cart condition without a time:** The user said they saw only `in_last_days` checks for `cart_added` and asked what happens if the condition comes without a time. It turned out that a cart condition without a time was rejected and that there was no direct way to say having added to the cart "before" or "never"; the AI had missed this in the design. The AI proposed the `ever` and `never` operators and tests 45-48, the user approved.
- **Tests must not be built around a single brief:** The user said that the tests must not be tailored to the "last 30 days" brief and that it must not be overlooked whether the fields and operators meet the requirements, and asked for mutation tests by field and operator.
- **Mutation trial (AI, `526f014`):** Of 161 deliberate faults, 73 were caught and 88 were not. Not caught: accepting a field-operator pair that is not allowed (67), fixing the number of days at 30 or cutting it at 365 (4), counting someone else's cart or orders (5), the period and month name in the description (11). The remaining 1 fault does not change the result. In its first review the AI had tried only 11 faults and had not seen these gaps. It proposed tests 49-54.
- **Date range and single order amount:** The AI proposed not adding these two and the number of cart additions because they are not in the requirement. The user did not accept: a requirements document can only give a few example briefs; since purchases and their dates are in our data, purchase or cart between two dates and the single order amount will be supported. The user asked to think about the number of cart additions together.
- **Tests and mutation:** The user asked for the proposed tests to be implemented and the mutation trial to become permanent, and wanted to discuss how 54 contradicted the decision "no randomness in scenario tests".
- **First run of the permanent mutation command (`87b25d8`):** 185 of 187 faults were caught. The subagent found the two that were not (someone else's order or cart in a purchase after the last cart) and stopped without adding an unapproved test; 62 was added for them.

**Agent review, last part (`67f64e6..0e9a861`)**

- `make test` passed; `make test-mutation` caught 276 of 276 faults (2 min 45 s). All 50 `Red-Test` commits of the ticket failed with the expected assertion in a separate copy.
- The comparison test found no difference between the SQL and the independent Go computation; 138 of the 200 rules select part of the people.
- **A flaw in the history:** Between `7aee14d` (failing test) and `6507069`, which makes it pass, there are `largest_order` commits; the `internal/db` tests fail in those commits. The subagent reported it, the history was not changed.

**Project check before closing (2026-12-26)**

- **The user's question:** Before the ticket was closed, the user asked whether we follow the case's expectations on separate responsibilities, security, scalability and maintainability, whether we assess how trustworthy our packages are, and whether a developer could easily take the project over.
- **What the AI found:** No finding that keeps this ticket open. Missing: a README, a rule for packages, a scan of Go packages and images, limits on requests, a database user with fewer rights, a seed that can be turned off, and any measurement of scale. Until then only npm packages had been checked, at the user's request.
- **Result:** The user approved the AI's proposal: a README, the decisions "Third-party packages and images" and "Scale of the recipient count", three criteria in 03 and the new ticket 21.
- **Language:** The user found the mixture of Turkish and English in the documents and comments strange and asked for all of it to be in English. The documents, tickets, comments and hook messages were translated; no expected result in a test changed.

**Changing the tree while `New` runs (2026-12-26)**

- **The question:** The user asked what `clone` is for. While explaining, the AI pointed out that `New` validates first and copies afterwards, so another goroutine could change the tree in between, and proposed copying first. In a trial that version crashed on a group that contains itself (stack overflow), so the AI withdrew it and proposed validating the copy a second time, with a test.
- **The user's steering:** The user asked which other scenarios might be needed; 65-67 come from that. The user then asked what a comment on `New` would help if Go does not guarantee consistent reads of memory that is being written, and whether another ticket takes a measure. No ticket did.
- **Result:** The AI dropped the second validation and its test: it would reject an invalid rule but not a wrong one that looks valid (30 days changed to 300). The measure is at the source, as a criterion in 03: the tree stays inside the function that builds it. The comment on `New` only informs its callers. The user approved.

**Agent review of tests 65-67 (`9b3e9a2..4f116be`, 2026-12-27)**

- The production code gained one comment line; no behavior changed. All three tests pass against the code as it was, as pinning tests should.
- The subagent broke the code on purpose for each test, and every fault made its test fail. The main session repeated four of them in a separate copy (`LastDays`, `Dates`, `Root()` without a copy, a new slice in `Condition`) with the same result, and ran the tests 30 times in a row without a failure.
- `make test` passed; `make test-mutation` caught 281 of 281 faults, 5 of them new.
- **Known weakness:** If the level limit is ever removed, 65 fails by using up memory instead of with a clear message.

## Handoff

- **Next is 21**, then 03. 21 needs no design note, but its test scope must be approved before any code.
- **Database role (21):** The `postgres` image makes `POSTGRES_USER` a superuser and runs its init scripts only on an empty volume, so an existing `pgdata` volume will not get a new role by itself. The user has such a volume in the `insider` project; do not delete it without asking.
- **Seed switch (21):** `db.Setup` applies migrations and seed in one transaction under one lock, and tests rely on it.
- **Measuring JIT again (21):** The heavy rule was an OR of 20 `total_spent gt` conditions with thresholds around 9,000,000,000 and periods of 3000-3019 days, run through `CountRecipients` in a temporary test.
- **Audit (21):** The checks behind the table in `DECISIONS.md` were `govulncheck` in the Go image, `npm audit` in the Node image and `aquasec/trivy` for the base images. `npm audit` already exits with an error because of the 5 accepted findings.
- **Open for 03:** Violation messages do not state the accepted range, although Claude will correct its rule from them; the AI proposed adding it, the user has not decided. A one-day range reads "5 Kasım 2025 - 5 Kasım 2025 arasında" on screen.
- **Commit commands:** `tdd-guard.sh` scans the whole shell command. A `git commit` together with a later `-n` flag, or with text about the hook setting, is blocked; run them separately.
- **Review method that worked:** Run `make test`, `make test-mutation` and your own deliberate faults at the same time in a separate clone.
