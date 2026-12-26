# 02: Segment kuralı

**What to build:** İç içe VE/VEYA koşullarından oluşan bir segment kuralı doğrulanır, okunur Türkçe koşullara çevrilir ve kaç kişiye uyduğu hesaplanır. Bu adımda Claude yoktur.

**Blocked by:** 01 (İskelet)

**Status:** ready-for-agent

- [ ] Kural domain'i Claude, HTTP ve veritabanı koduna bağımlı değildir
- [ ] Dokuz alan desteklenir: şehir, sepete ekleme ve alışveriş (son N günde veya iki tarih arasında), son sepete eklemeden sonra alışveriş, sepete ekleme sayısı, toplam sipariş sayısı, toplam harcama, en yüksek tek sipariş, kayıt tarihi
- [ ] En fazla 3 seviye ve 20 koşul; boş grup, bilinmeyen alan, alana uymayan operatör ve değer reddedilir. Hata, sorunlu koşulun yerini belirtir
- [ ] Sorgu parametreli kurulur; kuraldaki hiçbir değer SQL metnine eklenmez ve bu test edilir
- [ ] İzin filtresi kuraldan bağımsız olarak her kanal için backend tarafından uygulanır
- [ ] Kişi sayısı kanal bazında ve toplam tekil kişi olarak döner
- [ ] Sınır durumları test edilir: tam 30. gün, tam eşik tutarı, hiç siparişi olmayan kişi
- [ ] 20 gün önce alışveriş yapıp 5 gün önce sepete ekleyen kişi iki farklı yorumda farklı sonuç verir
- [ ] Koşulsuz kural geçerlidir ve "herkes" olarak işaretlenir

## Tasarım

**Durum:** kullanıcı tarafından onaylandı (2026-12-26). 4 ve 5, kullanıcının itirazı üzerine değişti.

**Paketler**

| Paket | Sorumluluk |
|---|---|
| `internal/segment` (yeni) | Kural ağacı, doğrulama, Türkçe açıklama. Standart kütüphane dışında yalnızca `person` (il listesi) ve `calendar`'ı import eder. JSON bilmez; LLM ve kayıt formatı 03'ün işidir. |
| `internal/calendar` (yeni) | Türkiye takvim günü. Bugün `seed` içinde duran `Date` ve `Today` buraya taşınır; `seed` aynı adları alias olarak korur, testleri ve parmak izi değişmez. |
| `internal/db` | Doğrulanmış kuralı SQL'e çevirir, izin filtresini ekler, sayar. |

**Yapı**

```go
type Node interface{ /* yalnızca Group ve Condition */ }
type Group struct { Connective Connective; Children []Node } // And | Or
type Condition struct { Field Field; Operator Operator; Value Value; LastDays *int }
// Value: Cities, Number, calendar.Date veya nil. LastDays: yalnızca order_count ve total_spent; nil = tüm zamanlar

func New(root Group) (Rule, error) // hata: Violations; her biri {Path []int, Code, Message}
func Everyone() Rule
func (Rule) IsEveryone() bool
func (Rule) Describe() Description // {Text, Children}

func (s *Store) CountRecipients(ctx, rule segment.Rule, now time.Time) (RecipientCounts, error)
// {Selected, Reachable {SMS, Email, Total}; Everyone bool}
```

- `Rule`'un içi dışarıya kapalıdır ve girdinin kopyasını tutar: doğrulanmamış veya sonradan değiştirilmiş ağaç SQL'e ulaşamaz.
- "Herkes" yalnızca `Everyone()` ile kurulur. Boş grup hatadır; ilk değer atanmamış `Rule{}` ise sayımda hata verir, herkese dönüşmez.
- Doğrulama ilk hatada durmaz, hepsini döner. `Path` kökten çocuk sıralarıdır (`[1 0]`: ikinci çocuğun ilk çocuğu); 03 bunu LLM'in öğe kimliğine çevirir.
- Kök her zaman gruptur ve 1. seviyedir. En fazla 3 grup iç içe geçer; koşullar seviye sayılmaz. Tek çocuklu grup geçerlidir.

**Alanlar**

| Alan | Operatörler | Değer |
|---|---|---|
| `city` | `in`, `not_in` | 1-81 il; listedeki yazımla, tekrarsız |
| `cart_added` | `in_last_days`, `not_in_last_days`; `in_dates`, `not_in_dates`; `ever`, `never` | 1-3650 gün; `DateRange`; yok |
| `purchased` | `in_last_days`, `not_in_last_days`; `in_dates`, `not_in_dates` | 1-3650 gün; `DateRange` |
| `purchased_after_last_cart` | `yes`, `no` | yok |
| `order_count` | `gt`, `gte`, `lt`, `lte`, `eq` | 0-1.000.000; isteğe bağlı dönem: son 1-3650 gün veya `DateRange` |
| `cart_count` | `order_count` ile aynı | `order_count` ile aynı |
| `total_spent` | `gt`, `gte`, `lt`, `lte`, `eq` | 0-10.000.000.000 kuruş (100 milyon TL); isteğe bağlı dönem: son 1-3650 gün veya `DateRange` |
| `largest_order` | `total_spent` ile aynı | `total_spent` ile aynı |
| `registered` | `on_or_after`, `on_or_before`, `in_last_days`, `not_in_last_days` | 2000-2100 arası gerçek tarih veya 1-3650 gün |

**Anlamlar**

1. **Son N gün takvim günüdür (Türkiye saati):** bugün ve önceki N gün. Tam 30. gün, saati ne olursa olsun dahildir; 31. gün değildir. *Alternatif:* şu andan geriye N × 24 saat; aynı kişi gün içinde segmente girip çıkardı.
2. **`not_in_last_days` tam tersidir:** hiç alışveriş yapmamış kişi "son 30 günde alışveriş yapmadı"ya uyar.
3. **`purchased_after_last_cart` sepete hiç eklememiş kişide ne `yes` ne `no`'ya uyar.** Uysaydı "sepete ekleyip almayan" segmentine sepeti hiç olmayanlar da girerdi. Sipariş, sepete eklemeden kesin olarak sonra olmalıdır; aynı an sayılmaz.
4. **Sipariş sayısı ve harcama isteğe bağlı bir dönem alır:** "son 30 günde en az 500.000 TL harcamış" tek koşuldur. Dönem yoksa tüm zamanlar sayılır ve açıklamada açıkça "Tüm zamanlarda" yazar. Dönemin gün sınırı 1. karardakiyle aynıdır. Dönemde siparişi olmayan kişide ikisi de 0'dır. Brief dönemi belirtmiyorsa sorulup sorulmayacağı 04'ün konusudur.
5. **Herkesi kapsayan kural reddedilmez, sonuçtan tanınıp işaretlenir.** `Reachable`, en az bir kanala izni olan bütün kişilerdir. `Everyone`, kural koşulsuzsa veya seçilen toplam ulaşılabilir toplama eşitse (ve 0 değilse) doğrudur. Böylece "en az 0 sipariş", 81 ilin tamamı ve "A VEYA A değil" aynı uyarıyı alır; kuralın yazılışına bakılmaz. Neredeyse herkesi seçen kural (80 il gibi) işaretlenmez, ama ekran iki sayıyı birlikte gösterebilir: "5.000 kişiden 4.950'si". `lt 0` da geçerlidir; kimseyi seçmez ve 08 boş listeyi zaten onaylatmaz.
6. **`Selected.Total`, kurala uyan ve en az bir kanala izni olan tekil kişidir.** Kurala uyan ama hiç izni olmayan kişi hiçbir sayıda yer almaz. Bir kanal kapatılırsa (04, 07) diğer kanalın sayısı toplamdır; yeni sorgu gerekmez.
7. **Kayıt tarihinde göreli gün de vardır** ("son 90 günde kayıt olan"). `DECISIONS.md` yalnızca "kayıt tarihi" diyor; göreli seçenek bu tasarımın eklemesidir.
8. **3 seviye, iç içe en fazla 3 gruptur** (bkz. Yapı).

**SQL:** Sabit SQL parçaları `$n` ile birleştirilir; şehir, sayı, tutar ve tarihlerin tümü parametredir. Gün sınırları `now`'dan Go'da hesaplanır, veritabanı saati kullanılmaz. Sepet ve siparişler `JOIN` yerine alt sorguyla okunur; böylece satırlar çoğalıp harcamayı şişirmez. Bütün sayılar tek sorgudan gelir. Kural ve izin koşulunu üreten kod ayrı durur; 08 alıcı listesini aynı kodla kurar.

**Kapsam dışı:** HTTP ucu, ekran, JSON (03); alıcı listesinin kaydı (08).

## Test kapsamı

**Durum:** kullanıcı tarafından onaylandı (2026-12-26). "K": kabul ölçütünün sırası, "T": yukarıdaki karar numarası. Sayım testleri gerçek PostgreSQL ile çalışır; `now` testte sabittir.

**Doğrulama (`internal/segment`)**

| # | Durum | Beklenen | Dayanak |
|---|---|---|---|
| 1 | Her alan, izin verilen her operatör ve geçerli değerle; `order_count` ve `total_spent` dönemli ve dönemsiz | Kabul | K2 |
| 2 | 3 iç içe grup; 4 iç içe grup | Kabul; ret, `Path` 4. seviyedeki grubu gösterir | K3 |
| 3 | Gruplara dağılmış 20 koşul; 21 koşul | Kabul; ret | K3 |
| 4 | Boş kök; içeride boş grup; bilinmeyen bağlaç; `nil` öğe | Ret, doğru `Path` | K3 |
| 5 | Bilinmeyen alan; başka alana ait operatör (`city` + `gte`); bilinmeyen operatör | Ret, doğru `Path` | K3 |
| 6 | Alana uymayan değer türü; eksik değer; `yes`/`no` ile verilen değer | Ret, doğru `Path` | K3 |
| 7 | Şehir: boş liste, listede olmayan il, `istanbul`, tekrar eden il | Ret | K3 |
| 8 | Sayı sınırları: gün ve dönem 0, 1, 3650, 3651; sayı ve tutarda -1, üst sınır, üst sınır + 1 | Yalnızca aralıktakiler kabul | K3 |
| 9 | Tarih: 30 Şubat, 29 Şubat 2028, 1999, 2000, 2100, 2101 | Yalnızca gerçek ve aralıktaki tarihler kabul | K3 |
| 10 | Dönem almayan bir alanda dönem (`city`, `purchased`) | Ret, doğru `Path` | T4 |
| 11 | Farklı dallarda iki hatalı koşul | İki hata da kendi `Path`'iyle döner | K3 |
| 12 | `New`'dan sonra girdi ağacını değiştirmek | Kural değişmez | Tasarım |
| 13 | `Everyone()`; koşullu kural | `IsEveryone` doğru; yanlış | K9 |
| 14 | `internal/segment`'in import'ları | Yalnızca standart kütüphane (`net/http` ve `database/sql` hariç), `person`, `calendar` | K1 (sabitleme) |

**Türkçe açıklama (`internal/segment`)**

| # | Durum | Beklenen | Dayanak |
|---|---|---|---|
| 15 | `city` `in` / `not_in` | "Şehir: İstanbul veya Ankara" / "Şehir şunlardan biri değil: İstanbul, Ankara" | K2 |
| 16 | `cart_added`, `purchased`, 30 gün | "Son 30 günde sepete ürün ekledi" / "... eklemedi"; "Son 30 günde alışveriş yaptı" / "... yapmadı" | K2 |
| 17 | `purchased_after_last_cart` | "Son sepete eklemesinden sonra alışveriş yaptı" / "Sepete ürün ekledi ama son eklemesinden sonra alışveriş yapmadı" | K2, T3 |
| 18 | `order_count` 3, beş operatör | "Tüm zamanlarda sipariş sayısı: 3 adetten fazla", "en az 3 adet", "3 adetten az", "en fazla 3 adet", "tam 3 adet" (hepsi aynı başlangıçla); 30 günlük dönemle başlangıç "Son 30 günde sipariş sayısı:" | K2, T4 |
| 19 | `total_spent` 123.456 kuruş; 500.000 kuruş | "Tüm zamanlarda harcama: en az 1.234,56 TL"; "... 5.000,00 TL"; "1.234,56 TL'den fazla" / "TL'den az", diğerleri 18'deki kalıpla; dönemle "Son 30 günde harcama:" | K2, T4 |
| 20 | `registered` | "Kayıt tarihi: 1 Ocak 2026 veya sonrası" / "... veya öncesi"; "Son 90 günde kayıt oldu" / "... olmadı" | K2 |
| 21 | İç içe gruplar | "Tümü sağlanmalı" (VE) ve "En az biri sağlanmalı" (VEYA); çocuklar sırasıyla ve aynı iç içelikle | K2 |
| 22 | `Everyone()` | "Herkes" | K9 |

**Sayım (`internal/db`)**

| # | Durum | Beklenen | Dayanak |
|---|---|---|---|
| 23 | `cart_added`, `purchased`, `registered`, son 30 gün: bugün; 30. günün ilk anı (00:00); ondan 1 saniye önce | Uyar; uyar; uymaz. `not_in_last_days` hepsinde tersi | K7, T1 |
| 24 | `now` Türkiye'de 00:30, UTC'de hâlâ önceki gün | Gün Türkiye saatine göre hesaplanır | T1 |
| 25 | Tam eşik tutarı, 1 kuruş altı, 1 kuruş üstü; beş operatör | Tam eşikte yalnızca `gte`, `lte`, `eq` uyar; diğerleri buna göre | K7 |
| 26 | Tam eşik sipariş sayısı, 1 eksik, 1 fazla; beş operatör | 25 ile aynı | K7 |
| 27 | İki siparişi ve üç sepet eklemesi olan kişi | Harcama iki siparişin toplamı, sipariş sayısı 2 | K2 |
| 28 | Hiç siparişi olmayan kişi | `order_count eq 0`, `total_spent lt 1` (dönemli ve dönemsiz), `purchased not_in_last_days` uyar; `purchased in_last_days`, `order_count gt 0` uymaz | K7, T2, T4 |
| 29 | 20 gün önce alışveriş, 5 gün önce sepet. (a) son 30 günde sepet VE son 30 günde alışveriş yok; (b) son 30 günde sepet VE son sepetten sonra alışveriş yok | (a) uymaz, (b) uyar | K8 |
| 30 | `purchased_after_last_cart`: sepetten sonra sipariş; aynı anda sipariş; iki sepet arasında sipariş; sepeti yok ama siparişi var | `yes`; `no`; `no`; hiçbiri | T3 |
| 31 | `city` `in` ve `not_in` | Yalnızca listedeki / listede olmayan iller | K2 |
| 32 | `registered` `on_or_after` ve `on_or_before`: günün ilk ve son saniyesi, bir önceki ve bir sonraki gün | Belirtilen gün her ikisinde de dahil | K2 |
| 33 | A VE (B VEYA C) ile (A VE B) VEYA C; yalnızca C'ye uyan kişi | İlkinde uymaz, ikincisinde uyar | K2 |
| 34 | Dört izin birleşiminden birer kişi; hem koşullu kural hem `Everyone()` | `Selected`: SMS 2, e-posta 2, toplam 3 | K5, K6, T6 |
| 35 | Bir tarafı izinsiz kişiye uyan VEYA kuralı | İzinsiz kişi sayılmaz | K5 |
| 36 | Bütün alanları içeren, aynı yapıda ama değerleri farklı iki kural; çalıştırılan SQL `pgx` tracer ile yakalanır | SQL metinleri birebir aynı, değerler yalnızca parametrelerde | K4 |
| 37 | `Rule{}` | Hata; sayı dönmez | Tasarım |
| 38 | Son 30 günde 300.000 TL, 60 gün önce 300.000 TL harcayan kişi; eşik en az 500.000 TL | Tüm zamanlarda uyar, son 30 günde uymaz | T4 |
| 39 | Dönemli sipariş sayısı ve harcama: 30. günün ilk anındaki sipariş; ondan 1 saniye önceki | Dahil; dahil değil | K7, T1, T4 |
| 40 | `Everyone()`; `order_count gte 0`; 81 ilin tamamı; "son 30 günde alışveriş yaptı VEYA yapmadı" | Hepsinde `Everyone` doğru | K9, T5 |
| 41 | Ulaşılabilir kişilerden biri dışında hepsini seçen kural; yalnızca izinsiz kişileri dışarıda bırakan kural | `Everyone` yanlış; doğru. `Reachable` ikisinde de aynı | T5 |
| 42 | Hiç ulaşılabilir kişi yokken koşullu kural; `Everyone()` | `Everyone` yanlış; doğru | T5, K9 |

**İncelemede eklenenler** (kullanıcı onayladı, 2026-12-26)

| # | Durum | Beklenen | Dayanak |
|---|---|---|---|
| 43 | Yalnızca SMS izni olan 1, yalnızca e-posta izni olan 2 kişi; hem koşullu kural hem `Everyone()` | `Selected` ve `Reachable`: SMS 1, e-posta 2, toplam 3 | K5, K6 (sabitleme) |
| 44 | `Root()`'tan dönen ağaçta şehri, dönemi ve bir koşulu değiştirmek | Kural değişmez | Tasarım (sabitleme) |

**Zamansız sepet koşulu** (kullanıcı onayladı, 2026-12-26): `cart_added` alanına değersiz `ever` ve `never` operatörleri eklenir.

| # | Durum | Beklenen | Dayanak |
|---|---|---|---|
| 45 | `cart_added` `in_last_days` ve `not_in_last_days`, gün verilmemiş | Ret, doğru `Path`; sessizce tüm zamanlara dönüşmez | K3 (sabitleme) |
| 46 | `cart_added` `ever` / `never`: değersiz; değerle; dönemle; başka bir alanda | Kabul; diğer üçü ret | Kullanıcının inceleme bulgusu, K3 |
| 47 | Açıklama | "Daha önce sepete ürün ekledi" / "Sepete hiç ürün eklemedi" | K2 |
| 48 | Sayım: 400 gün önce sepete ekleyen; hiç eklemeyen kişi | `ever` yalnızca ilkine, `never` yalnızca ikincisine uyar; ilki "son 30 günde sepete ekledi"ye uymaz | Kullanıcının inceleme bulgusu |

**Mutasyon denemesinin gösterdiği eksikler** (kullanıcı onayladı, 2026-12-26; 54 sabit tohumlu ayrı bir karşılaştırma testidir)

| # | Durum | Beklenen | Dayanak |
|---|---|---|---|
| 49 | 7 alanın her biri, bütün operatörlerle (`ever`, `never` dahil) | Yalnızca Alanlar tablosundaki çiftler kabul; diğer hepsi ret, doğru `Path` | K2, K3 |
| 50 | `cart_added`, `purchased`, `registered`: son 1, 7, 45, 400 ve 3650 gün; sınırın iki yanı, iki operatör | Sınır her N için 1. karardaki gibi | K2, T1 |
| 51 | Dönemli sipariş sayısı ve harcama: 1, 7, 90 ve 400 gün; sınırın iki yanı | 50 ile aynı sınır | T4 |
| 52 | Biri alışveriş ve sepet geçmişi olan, diğeri olmayan iki kişi; sepet, alışveriş, sipariş sayısı ve harcama alanlarının her operatörü. Kişiler farklı kanallara izinli, böylece kimin seçildiği sayıdan anlaşılır | Her kişi yalnızca kendi geçmişiyle değerlendirilir | K2 |
| 53 | Açıklamada 30 dışında dönemler (7, 365) ve on iki ayın adı | Doğru sayı ve ay | K2 |
| 54 | Bütün alan ve operatörlerden sabit tohumla üretilen iç içe 200 kural; seed'deki kişilerle | SQL'in seçimi, test içindeki bağımsız Go hesabıyla aynı. Hiç denenmeyen alan-operatör çifti varsa test kalır; kalan kural yazdırılır | K2, K5, K6 |

**Tarih aralığı, tek sipariş tutarı ve sepet sayısı** (kullanıcı onayladı, 2026-12-26)

- `DateRange {From, To}`: iki uç da dahildir; uçlardan biri boş bırakılabilir ("1 Kasım'dan beri").
- `cart_added` ve `purchased`: `in_dates`, `not_in_dates` operatörleri, değer `DateRange`. `not_in_dates` tam tersidir (T2 gibi).
- Dönem alan alanlarda `LastDays` yerine `Dates *DateRange` verilebilir; ikisi birlikte reddedilir.
- Yeni alan `largest_order`: kişinin en yüksek tutarlı tek siparişi. `total_spent` ile aynı operatörler, sınırlar ve dönem; siparişi olmayan kişide 0. "Tek seferde en az 1.000 TL" = `largest_order gte`.
- Yeni alan `cart_count`: sepete kaç kez eklediği. `order_count` ile aynı operatörler, sınırlar ve dönem.

| # | Durum | Beklenen | Dayanak |
|---|---|---|---|
| 55 | `cart_added`, `purchased` `in_dates` 1-30 Kasım: ilk günün ilk anı, son günün son saniyesi, bir saniye öncesi, ertesi gün; tek günlük aralık; yalnızca `From`; yalnızca `To`; hiç olayı olmayan kişi | İki uç dahil; `not_in_dates` hepsinde tersi | Kullanıcı kararı |
| 56 | `From` > `To`; iki uç da boş; 30 Şubat; 1999; yanlış değer türü; `LastDays` ile `Dates` birlikte; dönem almayan alanda `Dates` | Ret, doğru `Path` | K3 |
| 57 | Sipariş sayısı, harcama ve en yüksek siparişte `Dates` dönemi | Yalnızca aralıktaki siparişler sayılır | Kullanıcı kararı |
| 58 | `largest_order`: 600 TL + 500 TL siparişi olan kişi, eşik 1.000 TL; tam eşik, 1 kuruş altı ve üstü, beş operatör; hiç siparişi olmayan | `total_spent` uyar, `largest_order` uymaz; eşikte 25 gibi; siparişsiz 0 | Kullanıcı kararı |
| 59 | `cart_count`: 2, 3, 4 ekleme ile eşik 3, beş operatör; hiç eklemeyen; siparişleri de olan kişi; iki dönem türü | 26 gibi; 0; siparişler sayıyı çoğaltmaz | Kullanıcı kararı |
| 60 | Açıklamalar | "1 Kasım 2025 - 30 Kasım 2025 arasında alışveriş yaptı"; "1 Kasım 2025 veya sonrasında ..."; "30 Kasım 2025 veya öncesinde ..."; "Tüm zamanlarda en yüksek tek sipariş: en az 1.000,00 TL"; "Tüm zamanlarda sepete ekleme sayısı: en az 3 kez" | K2 |
| 61 | 49'un tablosuna ve mutasyon listesine yeni çiftler | Hepsi denenir, yakalanmayan hata kalmaz | Kullanıcı kararı |
| 62 | İkisinin de geçmişi olan iki kişi, `purchased_after_last_cart`. (a) A: sepet 10 gün önce, sipariş yok; B: sepet 8, sipariş 5 gün önce. (b) aynısı, A'nın sepeti 1 gün önce | İkisinde de `yes` yalnızca B, `no` yalnızca A | 61 (mutasyonun bulduğu iki boşluk) |
| 63 | `DateRange` ve `Dates` uçlarını `New`'a verilen veya `Root()`'tan dönen ağaçta sonradan değiştirmek | Kural değişmez | 12 ve 44'ün yeni değerlere uygulanması |

**Takvim (`internal/calendar`):** taşınan kod seed'in var olan testleriyle korunur; bu testler ve parmak izi değişmez.

**Bilerek test edilmeyenler:** hata mesajlarının tam metni (`Code` ve `Path` test edilir), sorgu hızı, kuralın JSON hali.

## Comments

**Tasarım incelemesi (2026-12-26)**

- **Dönemli harcama ve sipariş sayısı:** AI ikisini yalnızca tüm zamanlar üzerinden tasarladı. Kullanıcı, "son 1 ayda 500 bin TL harcamış" kitlesinin hedeflenip hedeflenemeyeceğini sordu; hedeflenemediği ortaya çıktı. AI isteğe bağlı dönem önerdi (`3d17d7e`).
- **Herkesi kapsayan koşul:** AI `gte 0` gibi koşulları reddetmeyi, 81 ili sınırlama olarak bırakmayı önerdi. Kullanıcı kabul etmedi: bunun pazarlamacının diline çok bağımlı bir süreç olduğunu, niyetin gerçekten herkes olabileceğini söyledi; reddetmek yerine büyük bir gönderim olacağını belirterek devam etmeyi ve 81 il durumunun da değerlendirilmesini istedi. AI ikisini de kapsayan, sonuçtan tanımayı önerdi (`3d17d7e`).

**Agent incelemesi (2026-12-26)**

- **Ana session'ın (AI) bulduğu iki test boşluğu:** Üretim koduna bilerek 11 hata eklendi; testler ikisini yakalamadı. Kod iki noktada da doğruydu, alt agent sabitleme testi ekledi. Kullanıcı ikisini de kapsama aldı.
  - 43: SMS ve e-posta sayıları yer değiştirirse test kalır; 34. testte beklenen iki sayı eşitti (`3feed14`).
  - 44: `Root()`'tan dönen ağacı değiştirmek kuralı değiştirmez (`69be919`).
- **Tasarıma ek:** `Rule.Root() (Group, bool)`. `internal/db` kapalı ağacı bununla okur; kopya döner, `Rule{}` için `false` verir.
- **Doğrulama:** 32 `Red-Test` commit'inin hepsi ayrı kopyada beklenen assertion ile kaldı, ardından gelen kodla geçti. `Test-Change-Approved` satırı yok. Altı kuralın sayıları 5.000 kişilik seed'de bağımsız bir Go hesabıyla aynı çıktı (geçici test, commit'lenmedi).
- **Kullanıcının önceliği:** Kullanıcı 43 ve 44'ün kapsamının ayrıntılı açıklanmasını istedi ve doğrulanmış kuralın dışarıdan değiştirilememesinin çok önemli olduğunu belirtti. AI bunun üzerine sınırı açıkça yazdı: koruma bellekteki `Rule` içindir. Veritabanından veya başka bir kaynaktan okunan kural yeniden `segment.New`'dan geçmelidir; bunun 03'e kabul ölçütü olarak eklenmesini önerdi. Kullanıcı onayladı, ölçüt 03'e eklendi.

**Kullanıcı incelemesi (2026-12-26)**

- **Zamansız sepet koşulu:** Kullanıcı `cart_added` için yalnızca `in_last_days` kontrolleri gördüğünü söyledi ve koşul zamansız gelirse ne olacağını sordu. Zamansız sepet koşulunun reddedildiği, "daha önce" veya "hiç" sepete ekleme için de doğrudan bir ifade olmadığı ortaya çıktı; AI tasarımda bunu atlamıştı. AI `ever` ve `never` operatörlerini ve 45-48. testleri önerdi, kullanıcı onayladı.
- **Testler tek brief'e göre kurulmamalı:** Kullanıcı, testlerin "son 30 gün" brief'ine aşırı uyarlanmaması, alan ve operatörlerin gereksinimleri karşılayıp karşılamadığının gözden kaçmaması gerektiğini söyledi ve alanlarla operatörlere göre mutasyon testleri istedi.
- **Mutasyon denemesi (AI, `526f014`):** 161 bilinçli hatadan 73'ü yakalandı, 88'i yakalanmadı. Yakalanmayanlar: izin verilmeyen alan-operatör çiftinin kabulü (67), gün değerinin 30'a sabitlenmesi veya 365'te kesilmesi (4), başka kişinin sepet veya siparişinin sayılması (5), açıklamada dönem ve ay adı (11). Kalan 1 hata sonucu değiştirmiyor. AI ilk incelemede yalnızca 11 hata denemişti ve bu boşlukları görmemişti. 49-54. testleri önerdi.
- **Tarih aralığı ve tek sipariş tutarı:** AI bu ikisini ve sepete ekleme sayısını, gereksinimde geçmediği için eklememeyi önerdi. Kullanıcı kabul etmedi: bir gereksinim dokümanı ancak birkaç brief örnekleyebilir; satın alma ve tarihi verimizde olduğu için iki tarih arası alışveriş veya sepet ile tek sipariş tutarı karşılanacak. Sepete ekleme sayısının birlikte düşünülmesini istedi.
- **Test ve mutasyon:** Kullanıcı önerilen testlerin uygulanmasını ve mutasyon denemesinin kalıcı olmasını istedi; 54'ün "senaryo testlerinde rastgelelik yok" kararıyla çelişmesini tartışmak istedi.
- **Kalıcı mutasyon komutunun ilk çalışması (`87b25d8`):** 187 hatadan 185'i yakalandı. Yakalanmayan iki hatayı (son sepetten sonra alışverişte başkasının siparişi veya sepeti) alt agent buldu ve onaysız test eklemeden durdu; 62 bunun için eklendi.

**Agent incelemesi, son bölüm (`67f64e6..0e9a861`)**

- `make test` geçti; `make test-mutation` 276 hatanın 276'sını yakaladı (2 dk 45 sn). Ticket'taki 50 `Red-Test` commit'inin hepsi ayrı kopyada beklenen assertion ile kaldı.
- Karşılaştırma testi SQL ile bağımsız Go hesabı arasında uyuşmazlık bulmadı; 200 kuralın 138'i kişilerin bir kısmını seçiyor.
- **Geçmişteki kusur:** `7aee14d` (kırmızı test) ile onu geçiren `6507069` arasında `largest_order` commit'leri var; bu ara commit'lerde `internal/db` testleri kalıyor. Alt agent bildirdi, geçmiş değiştirilmedi.
