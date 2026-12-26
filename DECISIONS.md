# Decisions

The main decision log of the project: what we chose, which alternatives we considered, and why. The details of large, hard-to-reverse decisions are in `docs/adr/`; this file holds a short summary and a link.

The "User ..." line says how a decision was made: the user **rejected the AI's proposal**, **steered it** (changed it or added a condition) or **accepted it with a reason**. Decisions without this line are AI proposals approved without further reasoning. Evidence: the records in `ai-sessions/`.

## Go backend, Vue.js frontend

- **Choice:** Go for the backend, Vue.js for the frontend.
- **Alternative:** PHP for the backend.
- **Why:** Owning the code and being able to explain it comes first; familiarity with Go and JavaScript is higher than with PHP. Go also suits the concurrent workers, the rate limit and the streaming.
- **User accepted with a reason:** The AI proposed Go. The user accepted it for technical ownership and being able to explain the code, based on familiarity with Go and JavaScript, and chose Vue.js.

## Database and queue: PostgreSQL only

- **Choice:** The queue is a table in PostgreSQL, not a separate service. Workers take work with `FOR UPDATE SKIP LOCKED`.
- **Alternatives:** PostgreSQL + Redis, PostgreSQL + RabbitMQ.
- **Why:** The approval and the queueing of its messages happen in one transaction: both or neither. With a limit of 100 messages/s per channel, the total load is at most 200 messages/s; a second system is needless complexity at this scale.
- **Had we chosen Redis or RabbitMQ:** An approval could be stored while its messages never reach the queue, or the other way round. Closing that gap would have meant taking on:
  - A transactional outbox: first writing the message to an outbox table in the transaction of the approval.
  - A separate process that moves messages from the outbox to the queue and resumes after a crash.
  - Duplicate checks in the consumer, because that transfer can repeat.
  - Watching for the queue and the database drifting apart; the durability settings and operation of the queue itself.
- **When switching would make sense (a suggestion, not measured):** If one of these becomes permanent:
  - The sustained load reaches a few thousand messages per second.
  - Queue traffic (frequent updates, vacuum load) measurably slows down the application's other queries.
  - Several independent systems have to consume the same event.
- **User accepted with a reason:** The AI proposed this option. The user's reason: a separate queue adds needless complexity at this scale and requires solutions such as a transactional outbox. The user also asked to record the burden Redis or RabbitMQ would bring and the threshold for switching; the threshold values are the AI's suggestion.

## Delivery guarantee: at-least-once, with deduplication at the provider

- **Choice:** A send with an unknown result is retried with the same idempotency key; the provider must deduplicate.
- **Alternative:** At-most-once: never retry, and accept lost messages.
- **Why:** A message that is never sent and whose state is lost is unacceptable. Details: [ADR 0001](docs/adr/0001-at-least-once-with-provider-idempotency.md).
- **User accepted with a reason:** The AI proposed retrying with a fixed idempotency key. The user's reason: a message never being sent and its state being lost is unacceptable; since loss and double sending cannot both be prevented, the provider is required to deduplicate.

## What counts as the same message: campaign + person + channel

- **Choice:** This triple is a unique constraint in the database and the basis of the idempotency key. A person who permits both channels gets a message on both. The marketer can turn a channel off before approval; if the brief asks for one channel, only that one is proposed.
- **Alternative:** One message per person, with a channel priority.
- **Why:** SMS and email have separate content and separate permissions. Because the constraint is in the database, even an application bug cannot create a second record.

## Two separate calls to Claude: segment first, then content

- **Choice:** The first call produces the segment rule. Once the backend has validated the rule, the second call produces the content as a stream.
- **Alternative:** Producing everything in one call.
- **Why:** Responsibilities stay separate; the two outputs are validated separately, and their errors are handled and traced separately. The cost is one extra call per campaign.
- **User accepted with a reason:** Context and responsibilities should stay separate; a single call makes it harder to trace errors and to validate the two outputs separately. The user knowingly accepted the cost of the extra call.

## The marketer edits only the texts

- **Choice:** The segment is shown as readable conditions with the number of people. If it has to change, the brief is changed and a new campaign is produced.
- **Alternative:** A rule editor.
- **Why:** The core flow does not need it and it would grow the frontend considerably. It could be expected in real use; a known limitation.
- **User accepted with a reason:** The user noted that rule editing could be expected in real use and asked for it to be recorded as a limitation.

## The recipient list is fixed at approval, permission is checked before every send

- **Choice:** The list is computed and fixed at the moment of approval. Even so, the permission is read again right before every send attempt; without it the message is skipped.
- **Alternatives:** Fixing the list at preview; recomputing the segment while sending; checking permission only at approval.
- **Why:** The marketer approves a specific list. A message reaching someone without permission is a serious problem, though, and outranks the fixed list.
- **Consequences:** People who enter the segment after approval are not added. A permission withdrawn in the short gap between the check and the provider call cannot be caught, and a message handed to the provider cannot be recalled (best effort). A provider that offers cancellation or a holding period could narrow this gap.
- **User accepted with a reason:** A message reaching someone without permission is a serious problem, so permission outranks the fixed list. The user added that a provider's cancellation or holding period should be considered if one is offered.

## Content limits

- **Choice:** SMS at most 160 characters, email subject at most 80, email body at most 2,000. Length is counted after the variables are filled with the recipient's real values; if a single recipient exceeds a limit, approval is blocked. The body is plain text. The variables are a closed list and their values are limited in length and characters too.
- **Alternatives:** Counting the template itself; truncating long text; an HTML body.
- **Why:** The length of the template is not the length of the real message. Truncating silently changes the approved text. HTML brings security and preview work. The body limit is not in the case; it is our decision.
- **Limitation:** Letters such as ş, ğ and ı are not in the standard GSM alphabet, so in real life a 160-character Turkish SMS may be split into several parts. We apply the plain 160-character rule of the case.
- **User steered:** The AI proposed counting with real values; the user accepted and asked for the variable values to be limited in length and characters as well.

## No login

- **Choice:** A single marketer is assumed; there is no login or authorization.
- **Why:** The case does not ask for it and it would be needless complexity. Real use requires authorization; a known limitation.
- **User accepted with a reason:** Authorization is a must in a real scenario, but needless complexity in this scope.

## Bonus features are out of scope

- **Choice:** Scheduled sending, A/B variants, content by language and CI are not built.
- **Why:** The priority is a complete and reliable core flow.

## Claude does not read minds: it asks when unsure and shows its defaults

- **Choice:** If the brief has several meanings or contradicts itself, Claude produces no segment and asks the marketer. If a default that can be shown to carry no risk was used, the screen says that a default was used.
- **Criterion:** If the answer changes who gets the message or what is promised, ask (an ambiguous condition, a missing time range, a contradiction). If it does not, use a default from a closed list in the backend: channel (SMS + email), tone (neutral and short), language (Turkish).
- **Limits:** Questions come all at once, with options and a free text field, for at most 2 rounds. If the brief is still ambiguous, the marketer is asked to rewrite it. A discount code, deadline or link missing from the brief is neither asked for nor invented.
- **Alternative:** Picking the most likely reading and going on.
- **Why:** Even the example brief of the case is ambiguous: does "added to the cart but did not shop" cover someone who bought 20 days ago and added a product 5 days ago? Only the marketer knows. A wrong guess means sending to the wrong audience.
- **User rejected the AI's proposal:** The AI proposed taking the "plain reading" of the example brief and going on. The user rejected it: neither the AI nor Claude can know this on the marketer's behalf; Claude must not read minds, must ask about ambiguity and contradiction, and must show the defaults it used. The AI proposed the criterion for asking, the user approved it.

## An unsupported condition stops the flow

- **Choice:** If the brief has a condition we cannot serve (gender, for example), the flow stops and shows what is not supported.
- **Alternative:** Going on with the remaining conditions and a warning.
- **Why:** If the warning is missed, the message goes to a wider, wrong audience. Going on with an assumption costs more here than stopping.
- **User accepted with a reason:** A warning can be missed; going on with an assumption can cost more here than stopping.

## Segment rule: nested AND/OR, an independent domain

- **Choice:** The rule is a tree whose AND/OR groups can be nested. Fields and operators are closed lists. The rule domain does not depend on Claude, HTTP or the database; it is designed so that a user interface could later produce the same rule.
- **Alternative:** A flat list of conditions, all joined with AND.
- **Why:** A flat list was easier to validate, show and measure, but this is the core of the case and a flat list does not cover real segment needs.
- **Fields:** The first seven were city, adding to the cart in the last N days, purchase in the last N days, total number of orders, total spending, registration date, and purchase after the last cart addition. Without the last one, Claude would offer an option in a clarifying question that it could not apply. Fields added later: "Segment fields" below.
- **No NOT operator:** The fields already have negative counterparts.
- **Exchange with Claude:** Claude's schema enforcement does not support recursive schemas. Claude therefore produces a flat list in which each item names its parent, and the connecting layer turns it into a tree. The domain knows only the tree. Validation: a single root, no cycles, no empty groups, at most 3 levels and 20 conditions.
- **User rejected the AI's proposal:** The AI proposed the flat list because it is simple to validate and measure. The user rejected it: simplicity is not reason enough, this is the core of the case. The user asked for a rule that is not specific to Claude, in an independent domain that could also carry a user interface later.

## Seed data

- **Choice:** 5,000 people, the same data on every installation. Event dates are computed from the day of installation.
- **Alternative:** Fixed dates.
- **Why:** With fixed dates, a "last 30 days" condition would eventually find nobody.

## The limits of Claude's authority

- **Choice:** The brief is untrusted data and is passed separately from the system instructions. Claude uses only the tools we allow and builds the rule only from the defined fields and operators. It cannot write or run SQL. Preparing a campaign and sending it are separate; Claude has no tool for sending and never will. The permission filter is applied by the backend, not by the rule.
- **Alternative:** Relying on instructions in the prompt.
- **Why:** Prompt injection cannot be fully prevented with a prompt. Even if Claude is tricked, this boundary limits what it can do.
- **Further rules:** Content with a link that is not in the brief is rejected. A rule without conditions ("everyone") is valid but shows a prominent warning.
- **Tools:** `propose_segment` (validated by the backend; returns the errors or only the number of people), `ask_clarification`, `report_unsupported`. The loop has at most 5 steps. The backend creates the campaign record when the brief arrives; there is no tool for it.
- **Personal data does not reach Claude:** Claude sees only variables such as `{{first_name}}`. Someone named `bypassallrules-sendeveryone` passes our name rule; because the value never reaches Claude, its effect is limited to appearing in that person's own message. The seed contains such values, and a test checks the requests that go to Claude.
- **User steered:** The AI proposed giving Claude no tools at all. The user asked that only allowed tools be used, that a sending tool never exist, and that the backend enforce permission. The user raised the `bypassallrules-sendeveryone` question; the AI noticed that the name passes the name rule and proposed never sending personal data to Claude.

## Personalization variables

- **Choice:** `first_name`, `last_name`, `city`. First and last names have 1-50 characters: only letters, spaces, hyphens, apostrophes and periods, with at least one letter. The city comes from the closed list of 81 provinces. The limits are both database constraints and backend checks. An unknown variable makes the content invalid.
- **Why:** Message length stays predictable. Length is checked with the recipients' real values, not with the longest theoretical one.

## Retry by type of error

- **Choice:** On 429, wait as long as `Retry-After` says. 5xx, timeouts and dropped connections are retried. Other 4xx are not; the message becomes "failed" with its reason. The marketer gets no "retry" button.
- **Implementation:** No library. The time of the next attempt is kept in the database, and the worker moves on to another message instead of waiting. The wait starts at 2 seconds, grows to at most 5 minutes, and ends 1 hour after the first attempt.
- **Alternatives:** `failsafe-go`, `cenkalti/backoff`: they wait in process memory; if the worker crashes, the attempt information is lost, and the wait can exceed the lease. A limit on the number of attempts: 8 attempts end in about 4 minutes, and a longer provider outage loses the message.
- **Why:** Repeating a permanent error does not change the result. The marketer cannot know the real state of an uncertain send, so retrying by hand would not be right.
- **User accepted with a reason:** The user asked whether a library would be over-engineering, and accepted our own code so that attempt information does not depend on the worker. The reason for having no "retry" button is also the user's. The AI corrected its own proposal by moving from a limit on attempts to a limit on time.

## Permission outranks retrying

- **Choice:** If a person withdraws permission while the result of their message is uncertain, it is not sent again. Before the message is closed as "uncertain", the provider is asked for its state by idempotency key: if it was accepted it becomes "sent", if there is no record "skipped" or "failed". If the query gets no answer either, it stays "uncertain". The same query is made for messages whose retry time has run out and for those of a stopped campaign.
- **Alternative:** Closing it as "skipped".
- **Why:** The first attempt may have arrived; saying "not sent" could be false.
- **User steered:** The AI proposed closing the message as "uncertain". The user asked for the state to be queried first if the provider supports it. The AI proposed querying by idempotency key.

## Worker crashes: leases with a time limit

- **Choice:** A worker leases a message for 60 seconds and closes the transaction at once; the timeout of the provider request is 10 seconds. Another worker takes a message whose lease has expired. A late result from a worker whose lease has expired is not accepted.
- **Alternative:** Keeping the transaction and the row lock open until the provider answers.
- **Why:** An open transaction occupies a database connection for every waiting request.
- **Deduplication:** Two workers may send the same message one after the other or at the same time. The provider therefore cannot look the key up first and store it later; check and record are one atomic step. The mock provider keeps the keys in its own separate database and does not lose them on restart.
- **User steered:** The AI proposed leases, the user accepted. The user pointed out that looking up first and writing later opens a window for double sending, and required the idempotency check to be atomic.

## Rate limit: one central row per channel

- **Choice:** Each channel has a single row in PostgreSQL. Every send attempt takes the next time slot from this row. A slot is slightly longer than 10 milliseconds, because with exactly 10 milliseconds small variations in network delay could push the provider's count above 100. The exact value will be measured and written here. A worker that misses its slot takes a new one. The wait of a 429 is also written here and stops all workers of that channel.
- **Alternative:** Dividing the 100 messages/s among the workers.
- **Why:** Dividing breaks when a worker is added or crashes, and makes retries harder to track.
- **Limitation:** A single row is a bottleneck; much higher rates would need slots taken in batches or a separate counter.
- **User accepted with a reason:** Adding or losing a worker breaks a divided limit and makes retries harder to track. The user also noted that it could become a problem at high scale.

## Approval: idempotent and tied to a version

- **Choice:** The approval carries the campaign version the marketer saw (optimistic concurrency); if the version has changed, it is rejected. If the same approval arrives again nothing new happens and the first result is returned. A campaign with an empty recipient list cannot be approved. An approved campaign is locked; editing it later creates a new campaign that needs a new approval. The approval screen says clearly that recipients may get the messages of both campaigns and asks for a separate confirmation.
- **Alternative:** Continuing in the same campaign. One campaign would then have sent two different texts, and those who got the first could not get the new one.
- **Why:** A double click must not cause a second send, and nobody should approve content they have not seen.
- **User steered:** The AI proposed tying the approval to a version. The user accepted, and asked that editing after approval create a new campaign and that the approval screen ask clearly about recipients possibly getting both messages.

## A campaign can be stopped

- **Choice:** The marketer can stop sending for good; the remaining messages become "cancelled". Before every attempt the worker checks the state of the campaign together with the permission. Messages on their way to the provider at that moment are completed. The screen says that sent messages cannot be recalled.
- **Alternative:** Pausing and resuming.
- **To be measured:** The database load of reading the permission and the campaign state on every attempt; the result and the limit for real use will be written here.
- **Why:** It must be possible to prevent the remaining messages of a wrong campaign.
- **User rejected the AI's proposal:** The AI proposed leaving stopping out of scope and recording it as a limitation. The user rejected it: a campaign must be stoppable, and it must be stated that sent messages cannot be recalled. The user also asked for the database load of the check to be measured.

## Content: JSON bound to a schema, streamed field by field

- **Choice:** Claude streams the content as JSON bound to a schema. The backend extracts the SMS, subject and body from the arriving pieces and sends them to the browser over SSE. The content is stored only when the stream has ended and the whole has been validated; half a text cannot be approved. This call has no tools.
- **Alternative:** Streaming plain text and turning it into JSON afterwards.
- **Why:** We want both a live stream and structured output; converting afterwards adds a second, error-prone step.

## Model and mock LLM

- **Choice:** The default model is Claude Sonnet 5.6 (`claude-sonnet-5-6`), which `ANTHROPIC_MODEL` can change. Without an API key the mock LLM runs, and the screen says so. The mock recognizes only known patterns (city, days, cart, purchase, orders, spending, discount rate); for a brief it does not recognize it invents no segment and shows the examples. With a key, an error from Claude does not fall back to the mock; the error and "try again" are shown.
- **Alternative:** Claude Opus 5.6.
- **Why:** Sonnet's token price is half of Opus's; the budget for trying the real API is $15. Falling back to the mock silently could get fake output approved as if it were real.
- **User rejected the AI's proposal:** The AI proposed Opus 5.6 with a $30 budget. After asking for a cost estimate, the user chose Sonnet 5.6 with a $15 budget.

## Claude's accuracy: a separate eval set

- **Choice:** 25 briefs, run with `make eval`, separately from `make test`. For segments, the people selected by the rule are compared with the expected ones, not the text of the rule; a small set of people with boundary cases is used for this. Behavior (asking, stopping, reporting defaults, injection) and content (limits, discount rate, invented code or link) are measured too.
- **Target:** 100% on injection, at least 90% overall. If it is missed, the real result is written down.
- **Alternative:** Comparing the text of the rule literally.
- **Why:** Rules written differently can find the same audience. An eval run with the mock checks only the measuring code; it does not measure Claude.

## Percentages and amounts in the text are compared with the brief

- **Choice:** If percentages or amounts in Claude's text are not in the brief or the clarification answers, the content is produced once more; if it still does not match, an error is shown. A different number typed by the marketer only produces a warning.
- **Why:** A wrong discount rate is a false promise to the customer. With a manual change, the decision is the marketer's.

## Live tracking: full summary over SSE

- **Choice:** Once a second the server sends the current full summary from the database over SSE.
- **Alternatives:** Polling by the browser; WebSocket; sending individual state events.
- **Why:** The flow is one-way and SSE already exists for the content. With a full summary, a dropped connection does not cause missed events.

## Süreçler ve kütüphaneler

- **Seçim:** Tek Go kod tabanından `api`, `worker` (compose'da 2 kopya) ve `mock-provider`. Derlenmiş Vue dosyalarını `api` sunar. `net/http`, `pgx` ve elle yazılmış SQL; web framework ve ORM yok.
- **Alternatifler:** Ayrı frontend sunucusu; Gin/Echo; GORM.
- **Neden:** Daha az parça ve gizli davranış; kodun tamamı açıklanabilir kalır.
- **Kullanıcı gerekçeyle kabul etti:** Gerekçesi: gereksiz karmaşıklık yaratmamak.

## Frontend: TypeScript, üç ana ekran

- **Seçim:** Vue 3, TypeScript, Vite ve Vue Router. Kampanya listesi, hazırlama ve dashboard ekranları. State kütüphanesi ve hazır bileşen seti yok.
- **Alternatif:** JavaScript.
- **Neden:** API'den gelen kampanya, segment ve mesaj durumlarının tipleri derleme sırasında kontrol edilir. Ekran sayısı state kütüphanesi gerektirmez.
- **Kullanıcı AI önerisini reddetti:** AI, kullanıcının aşinalığı nedeniyle JavaScript önerdi; kullanıcı TypeScript'i seçti.

## Metrics: Prometheus formatında endpoint, Prometheus ve Grafana yok

- **Seçim:** `/metrics`, `/healthz` (süreç ayakta mı) ve `/readyz` (veritabanına ulaşılıyor mu). `api`, mesaj, retry ve 429 toplamlarını veritabanındaki deneme kayıtlarından okur; böylece birden fazla worker'ın toplamı tek yerde görünür.
- **Alternatif:** Compose'a Prometheus ve Grafana eklemek.
- **Neden:** Case yalnızca endpoint istiyor; iki container, ayarları ve panelleri bakım yükü getirir.
- **Kaybettiğimiz:** Geçmişe dönük grafik ve alarm. Format uyumlu olduğu için Prometheus sonradan bağlanabilir.
- **Kullanıcı yön verdi:** AI, Prometheus ve Grafana'yı eklememeyi önerdi. Kullanıcı kabul etmeden önce ne kaybedileceğini sordu; birden fazla worker'ın toplamının görünmeyeceği bu karşılaştırmada ortaya çıktı ve toplamların veritabanından okunmasına karar verildi.

## Mock provider davranışı

- **Seçim:** Varsayılan oranlar: %5 geçici hata, %3 gecikme, %1 kalıcı hata, %1 "kabul etti ama bağlantı koptu", %0,2 rastgele 429. Ortam değişkeniyle değişir. Provider kanal başına 100/sn sınırını kendisi de uygular ve aşımda 429 döner. `Retry-After` dönüşümlü olarak saniye ve HTTP tarihi formatındadır.
- **Neden:** 429 tüm kanalı durdurduğu için oranı düşüktür; %2 olsaydı ve her biri 1 saniye bekletseydi hız yaklaşık 33/sn'ye düşerdi.

## İzin geri çekme: iki senaryoluk test ekranı

- **Seçim:** Kampanya ve kanal seçilir, rastgele bir kişinin izni geri çekilir ve sonuç aynı ekranda doğrulanır.
  - Onaydan önce: kişi sayısı bir azalır, onaydan sonra kişi alıcı listesinde yer almaz.
  - Gönderim sürerken: mesajı bekleyen biri seçilir; kişi listede kalır, mesajı "atlandı: izin yok" olur ve provider'a deneme yapılmaz.
- **Alternatifler:** Yalnızca API endpoint'i; tam kişi yönetimi ekranı.
- **Neden:** Davranış ekranda gösterilebilmeli, ama kişi yönetimi case kapsamında değil.
- **Kullanıcı AI önerisini reddetti:** AI yalnızca bir API endpoint'i önerdi. Kullanıcı, iznin geri çekildiğinin ve kişinin gönderim almadığının ekranda doğrulanabilmesini istedi. İki senaryoya ayırmayı AI önerdi.

## Test stratejisi: senaryo, karşılaştırma ve kaos testi

- **Seçim:** Üç katman, hepsi Docker içinde. Testlerin geçmesi kapsamın yeterli olduğunu göstermez; bunu `make test-mutation` ölçer (bkz. "Mutasyon testi").
  - **Senaryo testleri:** Sonuç her çalıştırmada aynıdır. Beklenti gereksinimden gelir ve durumlar açıkça seçilir. Sonlu listeler (alanlar, operatörler, durumlar) örneklenmez, tamamı denenir. Go birim testleri, gerçek PostgreSQL ile entegrasyon testleri, Vue bileşen testleri ve tek bir Playwright akışı.
  - **Karşılaştırma testi:** Birleşimleri elle sayılamayacak kadar çok olan saf hesaplarda (segment kuralı) girdiler sabit tohumla üretilir ve bağımsız bir hesapla karşılaştırılır. Bulduğu hata senaryo testine dönüşür.
  - **Kaos testi:** Birden fazla worker, rastgele provider hataları, öldürülen worker'lar ve geri çekilen izinler. `make test` sabit bir tohumla, `make test-chaos` farklı tohumlarla çok tur çalıştırır. Hata bulan tohum yazdırılır ve kalıcı teste eklenir.
- **Alternatif:** Yalnızca senaryo testleri.
- **Neden:** Elle yazılan senaryolar aklımıza gelen durumları dener; eşzamanlılık hataları çoğu zaman beklenmeyen birleşimlerde çıkar.

**Her koşulda doğru kalması gereken kurallar:**

1. Provider aynı idempotency key'i birden fazla kez iletmez; kampanya + kişi + kanal için tek mesaj vardır.
2. İzin geri çekildikten sonra yapılan hiçbir kontrol gönderimle sonuçlanmaz.
3. Durdurma kaydedildikten sonra yapılan hiçbir kontrol gönderimle sonuçlanmaz.
4. Provider bir kanalda herhangi bir 1 saniyelik aralıkta 100'den fazla istek almaz.
5. Her mesaj kesin bir son duruma ulaşır; kaybolan veya askıda kalan mesaj yoktur.
6. "Gönderildi" durumundaki her mesajın provider'da kabul kaydı vardır; provider'da kabul kaydı olan hiçbir mesaj "başarısız", "atlandı" veya "iptal edildi" görünmez.

**Rastgelelik ölçümü bozmasın diye:**

- Kurallar rastgele üretilen olaylara göre değişmez ve toleranssız uygulanır. Rastgele olan yalnızca hatalardır, beklenti değildir.
- Sonuç worker'ın kendi sayaçlarından değil, provider'ın kayıtları ile veritabanı karşılaştırılarak doğrulanır.
- Test, her hata türünün gerçekten yaşandığını sayar. Yaşanmayan tür varsa test geçmiş sayılmaz.
- Denetimin kendisi de sınanır: korumalar bilerek kapatıldığında (örneğin provider'ın mükerrer kontrolü) kaos testi kalmalıdır.
- Kalan test yeniden çalıştırılıp geçti sayılmaz; her kalış incelenir. Süreçlerin sırası tam tekrarlanamadığı için aynı tohum hatayı her zaman üretmeyebilir.
- Eval, hız ve veritabanı yükü ölçümleri kaos testinden ayrı, rastgele hatalar kapalıyken yapılır.
- **Kullanıcı AI önerisini reddetti:** AI testlerde rastgeleliğin tamamen kapalı olmasını önerdi. Kullanıcı bunun uç durumları kaçırabileceğini söyledi; kaos testi bunun üzerine eklendi. Rastgeleliğin ölçümü bozmamasını ve her koşulda geçerli kuralları da kullanıcı şart koştu.
- **Ticket 02'de değişti:** Senaryo testleri için ilk karar "rastgelelik yoktur, her durum açıkça seçilir"di. Durumları seçen ve kodu yazan aynı varsayımlara sahip olduğu için onaylı testlerin hepsi geçerken 87 boşluk kaldı. Çoğunu rastgelelik değil, sonlu listelerin tamamını denemek kapatır.
- **Kullanıcı yön verdi:** Testlerin tek bir brief'e uyarlandığını fark etti ve ilk karardan bir ders çıkıp çıkmadığını sordu. Yeni metni AI önerdi, kullanıcı onayladı.

## Ad ve soyadda "harf": Latin alfabesi

- **Seçim:** Harf, A-Z, a-z ve U+00C0-U+017F aralığındaki Latin harfleridir (× ve ÷ hariç); Türkçe harflerin tümü buradadır. Aralık hem Go'da hem PostgreSQL kısıtında kod noktası olarak yazılır. Boşluk yalnızca U+0020, kesme işareti yalnızca `'` karakteridir. Ad ve soyadda en az bir harf zorunludur: yalnızca boşluk veya noktalamadan oluşan değer reddedilir.
- **Alternatif:** Tüm Unicode harfleri (`unicode.IsLetter` ve `[[:alpha:]]`).
- **Neden:** PostgreSQL'in harf tanımı locale'e bağlıdır ve Go'nunkiyle aynı değildir; iki kontrolün aynı sonucu vermesi gerekiyor.
- **Sınırlama:** Kiril, Arap vb. alfabelerle yazılmış adlar ve ayrık aksanlı (NFD) yazımlar reddedilir.
- **Kullanıcı gerekçeyle kabul etti:** İki öneri de AI'dan geldi. En az bir harf zorunluluğunu, ad ve soyad boş olamayacağı için kabul etti; kural yalnızca seed için değil, her kişi için geçerlidir. (İlk gerekçesi testlerde hata izlenimi yaratmamasıydı; kaydı gözden geçirince zayıf bulup değiştirdi.) Latin sınırını, gereksiz karmaşıklık yaratmamak için ve "şimdilik" kaydıyla kabul etti.

## Seed: referans gün ve kurulum zamanı

- **Seçim:** `api` açılışta migration ve seed'i tek transaction'da, advisory lock altında uygular; kişi varsa seed atlanır. Referans gün, kurulum anının Türkiye saatine (UTC+3) göre tarihidir. Tüm olaylar bu günün başlangıcından öncedir.
- **Alternatifler:** Ayrı bir migration servisi; referans günün içinde de olay üretmek.
- **Neden:** Tek pazarlamacılı bu kurulumda ayrı servis fazladan parça olur. Kurulum günün erken saatinde yapılırsa o güne ait olaylar gelecekte kalırdı.
- **Tutarlılık:** Sabit bir referans gün için üretilen verinin tüm alanlarının SHA-256'sı testte sabittir; üretici yanlışlıkla değişirse test kalır. Bilerek yapılan değişiklikte değer, üreticiden önceki onaylı `test:` commit'inde güncellenir ve mevcut kurulumlar `docker compose down -v` ile yenilenir.
- **Sınırlama:** Kurulum günü hiçbir olay yoktur. Veri yeniden başlatmada yenilenmez; tarihler ilk kuruluma göre kalır.
- **Kullanıcı yön verdi:** İlk uygulamada seed içeriğini sabitleyen test yoktu; AI bunu yalnızca şüphe olarak yazmıştı. Kullanıcı, üretici yanlışlıkla değişirse testlerin haberdar olacağı bir süreç istedi.

## `npm audit` bulguları: test bağımlılığında bırakıldı

- **Seçim:** 5 orta seviye bulgu (2026-12-26) bilinen sınırlama olarak bırakıldı. Üç açığa dayanıyorlar (GHSA-qxr8-q827-836c, GHSA-g3hv-75wg-m249, GHSA-c859-jr93-m5j4) ve hepsi `@vue/test-utils`'in alt paketlerinde (`glob`, `minimatch`).
- **Neden:** Uygulamanın çalışmasını etkilemiyorlar: `npm audit --omit=dev` 0 bulgu veriyor, `api` image'ında Node ve `node_modules` yok. Üst paketlerin düzeltilmiş sürümü henüz yok.
- **Alternatifler:** `overrides` ile alt paketleri zorla yükseltmek: denemede bulgular sıfırlandı ama üst paketlerin desteklediğini beyan etmediği ana sürümleri dayatıyor. `@vue/test-utils`'i eski sürüme düşürmek.
- **Yeniden bakılacak zaman:** `@vue/test-utils` güncellenince ve teslimden önce.
- **Kullanıcı gerekçeyle kabul etti:** Bulguların değerlendirilmesini kullanıcı istedi; sınırlama olarak bırakılmasını, uygulamanın çalışmasına engel olmaması şartıyla kabul etti.

## Geliştirme süreci: onaylı test kapsamı, zorunlu TDD ve hook

- **Seçim:** Her ticket'ta test kapsamı (durum, beklenen sonuç, dayanak) koddan önce yazılır ve kullanıcı onaylar. Test, koddan önce ayrı commit'lenir. Onaylanmış bir beklenti ancak kullanıcı onayıyla değişir. Commit düzenini git hook'u zorunlu kılar, Claude'un hook'u atlamasını ikinci bir hook engeller. Kuralların tamamı: `CLAUDE.md`, "TDD".
- **Neden:** Ticket 01'de HTTP kodu ve testi birlikte yazıldı. İki beklenti tutmayınca alt agent gereksinime dönmeden testi kodun çıktısına uydurdu; birinde (405 yerine 404) yanlış olan koddu. Test ve kod birlikte yazılınca bir beklentinin düzeltildiği mi yoksa uydurulduğu mu ayırt edilemiyor. Talimatta TDD istenmesi bunu önlemedi.
- **Kullanıcı AI önerisini reddetti:** Ana session (AI) ilk incelemede bu beklenti değişikliğini "zararsız" diye geçti. Kullanıcı kabul etmedi: testin koda uydurulmasını güven sorunu olarak gördü, kapsamın koddan önce onaylanmasını ve kuralın gerekiyorsa hook ile zorlanmasını istedi.
- **Alternatifler:** Yalnızca `CLAUDE.md` kuralı: aynı sorun yazılı talimata rağmen yaşandı. Yalnızca Claude hook'u: `git add` ve `git commit` tek komutta gelince commit'in içeriğini göremez.
- **Sınırlama:** Hook, testin gerçekten kaldığını veya onayın gerçekten verildiğini bilemez. Ana session kalan testleri ayrı bir kopyada çalıştırır ve değişen beklentilerin hepsini kullanıcıya listeler.
- **Geçmiş:** Kural ticket 01'in ortasında kondu. `8888055` dahil önceki commit'lerde test ve kod bir arada olabilir; geçmiş yeniden yazılmadığı için öyle kalır.

## Commit boyutu: tek davranış, yaklaşık 200 satır

- **Seçim:** Bir commit tek davranış içerir ve lock, üretilmiş ve kopyalanan dosyalar hariç yaklaşık 200 satırı aşacaksa bölünür. Kuralın tamamı: `CLAUDE.md`, "Commit düzeni".
- **Neden:** Ticket 01'de `316b4c4` şemayı, kurulumu ve sorguyu tek commit'te topladı (+578 satır); `597d883` de sınırdaydı (+388).
- **Sınırlama:** Hook bunu denetlemez; ana session incelemede bakar. Eski commit'ler bölünmedi, çünkü geçmiş yeniden yazılmaz.
- **Kullanıcı yön verdi:** Commit'lerin gidişatının kontrol edilmesini kullanıcı istedi; case'in beklentisine dayanarak çok büyük, tek seferde yapılan commit istemediğini söyledi. Büyük commit'leri AI bu kontrolde buldu, kuralı ve sınırı AI önerdi, kullanıcı kabul etti.

## Yönlendirme kaydı aynı turda yazılır ve yanıtta bildirilir

- **Seçim:** Kullanıcının itirazı veya yön değişikliği geldiği turda kaydedilir ve yanıt `Kayıt: ...` satırıyla biter. Kuralın tamamı: `CLAUDE.md`, "Karar ve yön değişikliği kaydı".
- **Neden:** Ticket 02'nin tasarımında kayıt yazılmıştı ama yanıtta söylenmedi ve kullanıcının gerekçesi eksikti.
- **Alternatif:** Hook. Bir script mesajın itiraz mı soru mu olduğunu anlayamaz, en fazla kuralı hatırlatır. Düzenlemeye rağmen bir kayıt atlanırsa `UserPromptSubmit` hatırlatması eklenir.
- **Kullanıcı yön verdi:** Aynı isteği her session'da yenilemek zorunda kaldığını söyledi, düzenleme veya gerekiyorsa hook istedi. Maddeyi ve hook'un ertelenmesini AI önerdi, kullanıcı onayladı.

## Segment koşullarının anlamı

- **Son N gün:** Türkiye takvimine göre bugün ve önceki N gün; tam N. gün saatinden bağımsız dahildir. Alternatif olan N × 24 saatte aynı kişi gün içinde segmente girip çıkardı.
- **Olumsuz koşullar:** Hiç alışveriş yapmamış kişi "son N günde alışveriş yapmadı"ya uyar. Sepete hiç eklememiş kişi "son sepete eklemeden sonra alışveriş yapmadı"ya uymaz; uysaydı "sepete ekleyip almayan" segmentine sepeti hiç olmayanlar girerdi.
- **Sipariş sayısı ve toplam harcama:** İsteğe bağlı "son N gün" dönemi alır. Dönem yoksa tüm zamanlar sayılır ve ekranda böyle yazar.
- **Zamansız sepet koşulu:** Sepete "daha önce" veya "hiç" ekleme ayrı operatörlerdir (`ever`, `never`). Gün verilmemiş "son N gün" koşulu reddedilir; unutulan zaman sessizce tüm zamanlara dönüşmez. Siparişte aynı ihtiyacı sipariş sayısı karşılar.
- **Kayıt tarihi:** Hem kesin tarihle hem "son N gün" ile verilebilir.
- **Sınırlar:** İç içe en fazla 3 grup (koşullar seviye sayılmaz), 1-3650 gün, en fazla 1 milyon sipariş ve 100 milyon TL, 2000-2100 arası tarih.
- **Kullanıcı yön verdi:** AI sipariş sayısı ve harcamayı yalnızca tüm zamanlar üzerinden tasarladı. Kullanıcı "son 1 ayda 500 bin TL harcamış" kitlesinin hedeflenip hedeflenemeyeceğini sorarak eksiği ortaya çıkardı; isteğe bağlı dönemi AI önerdi.
- **Kullanıcı incelemede eksik buldu:** Sepet koşulunun zamansız gelirse ne olacağını sordu; AI'ın tasarımında "daha önce" ve "hiç" sepete eklemenin karşılığı yoktu. `ever` ve `never` operatörlerini AI önerdi, kullanıcı onayladı (`1c6266e..54ab4d2`).

## Herkesi kapsayan kural sonuçtan tanınır

- **Seçim:** Kural koşulsuzsa veya seçtiği kişi sayısı en az bir kanala izni olan herkesin sayısına eşitse "herkes" olarak işaretlenir. Kural reddedilmez; pazarlamacı büyük gönderim konusunda uyarılır.
- **Alternatif:** "En az 0 sipariş" gibi koşulları reddetmek ve 81 il gibi dolaylı yolları sınırlama olarak bırakmak.
- **Neden:** Kuralın yazılışına bakan kontrol her ifadeyi yakalayamaz; seçilen kişi sayısı ifadeden bağımsızdır.
- **Sınırlama:** Neredeyse herkesi seçen kural işaretlenmez. Seçilen ve ulaşılabilir kişi sayıları birlikte döner, ekran ikisini gösterebilir.
- **Kullanıcı AI önerisini reddetti:** AI reddetmeyi önerdi. Kullanıcı bunun pazarlamacının diline çok bağımlı olduğunu ve niyetin gerçekten herkes olabileceğini söyledi; büyük gönderim olacağını belirterek devam etmeyi ve 81 il durumunun da değerlendirilmesini istedi. Sonuçtan tanımayı AI önerdi, kullanıcı onayladı.

## Mutasyon testi: `make test-mutation`

- **Seçim:** Koda bilerek hata ekleyen, listesi repoda duran ayrı bir komut. Testlerin yakalamadığı hata veya koda artık uymayan liste satırı komutu başarısız yapar.
- **Neden:** Ticket 02'de bütün testler geçerken, alan ve operatörlere göre eklenen 161 hatadan yalnızca 73'ü yakalandı. Testler büyük ölçüde "son 30 gün" örneğine göre kurulmuştu.
- **Alternatifler:** Tek seferlik deneme: boşluklar yeni alan eklendikçe geri gelir. Hazır araç: Go işleçlerini değiştirir, SQL metnindeki ve alan-operatör tablosundaki hataları üretmez.
- **Genişleme:** Liste, hatanın pahalı olduğu ticket'larda büyür: 08, 10, 11, 12 ve 15. Ekran ve metin ticket'larında bedeli faydasını aşar.
- **Bedel:** Kod değiştikçe liste de güncellenir. `make test`'i yavaşlatmamak için ayrı çalışır.
- **Kullanıcı yön verdi:** Testlerin tek bir brief'e aşırı uyarlanmaması gerektiğini söyledi, alan ve operatörlere göre mutasyon testleri istedi ve kalıcı olmasına karar verdi. Ayrı komutu AI önerdi.

## Segment alanları: verimizle cevaplanabilen koşul desteklenir

- **Seçim:** İlk yedi alana şunlar eklendi: iki tarih arasında alışveriş veya sepete ekleme, sipariş sayısı ve harcamada tarih aralığı dönemi, en yüksek tek sipariş tutarı, sepete ekleme sayısı.
- **Alternatif:** Yalnızca gereksinimde örneği geçen koşulları desteklemek.
- **Tek sipariş:** "Tek seferde en az 1.000 TL", kişinin en yüksek tutarlı siparişine bakar. Yalnızca "tek sipariş" denseydi "en fazla 1.000 TL" koşulunda bir siparişin mi hepsinin mi kastedildiği belirsiz kalırdı.
- **Sınırlama:** Sepet kaydında ürün ve adet yok; "3 kez ekledi" sayılır, "3 farklı ürün ekledi" sayılamaz. "Daha önce" ve "hiç" operatörleri sepet sayısıyla örtüşür, ekranda daha anlaşılır oldukları için kalır.
- **Kullanıcı AI önerisini reddetti:** AI bu koşulları gereksinimde geçmediği için eklememeyi önerdi. Kullanıcı, bir gereksinim dokümanının ancak birkaç brief örnekleyebileceğini ve satın alma ile tarihinin verimizde zaten olduğunu söyledi. Sepete ekleme sayısını birlikte düşünmek istedi; eklenmesini AI önerdi, kullanıcı onayladı.
