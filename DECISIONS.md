# Kararlar

Projenin ana karar belgesi: ne seçtik, hangi alternatifleri değerlendirdik, neden. Büyük ve geri dönmesi zor kararların ayrıntısı `docs/adr/` altındadır; burada kısa özet ve link bulunur.

Kararın nasıl alındığı "Kullanıcı ..." satırındadır: **AI önerisini reddetti**, **yön verdi** (öneriyi değiştirdi veya bir şart ekledi) ya da **gerekçeyle kabul etti**. Bu satırın olmadığı kararlarda AI'ın önerisi ek gerekçe olmadan onaylanmıştır. Dayanak: `ai-sessions/` kayıtları.

## Backend Go, frontend Vue.js

- **Seçim:** Backend Go, frontend Vue.js.
- **Alternatif:** Backend için PHP.
- **Neden:** Kodu sahiplenmek ve yorumlayabilmek öncelikli; Go ve JavaScript aşinalığı PHP'den yüksek. Eşzamanlı worker, rate limit ve stream ihtiyacı da Go'ya uygun.
- **Kullanıcı gerekçeyle kabul etti:** AI Go'yu önerdi. Kullanıcı teknik sahiplik ve kodu yorumlayabilmek için, Go ve JavaScript aşinalığına dayanarak kabul etti; Vue.js'i kendisi seçti.

## Veritabanı ve kuyruk: yalnızca PostgreSQL

- **Seçim:** Kuyruk ayrı bir servis değil, PostgreSQL'de bir tablo. Worker'lar işi `FOR UPDATE SKIP LOCKED` ile alır.
- **Alternatifler:** PostgreSQL + Redis, PostgreSQL + RabbitMQ.
- **Neden:** Onay ve mesajların kuyruğa eklenmesi tek transaction'da olur: ya ikisi de gerçekleşir ya hiçbiri. Kanal başına 100 mesaj/sn sınırıyla toplam yük en fazla 200 mesaj/sn; bu ölçekte ikinci bir sistem gereksiz karmaşıklık.
- **Redis veya RabbitMQ seçseydik:** Onay veritabanına yazılıp mesaj kuyruğa yazılamayabilirdi (ya da tersi). Bunu kapatmak için şunları üstlenmemiz gerekirdi:
  - Transactional outbox: mesajı önce onayla aynı transaction'da bir outbox tablosuna yazmak.
  - Outbox'tan kuyruğa aktaran, çökerse kaldığı yerden süren ayrı bir süreç.
  - Aktarım tekrarlanabileceği için tüketicide mükerrer kontrolü.
  - Kuyruk ile veritabanındaki durumun ayrışmasını izlemek; kuyruğun kendi kalıcılık ayarları ve işletimi.
- **Geçişin mantıklı olacağı eşik (öneri, ölçülmedi):** Şunlardan biri kalıcı hale gelirse:
  - Sürekli yük saniyede birkaç bin mesaja çıkarsa.
  - Kuyruk trafiği (sık güncelleme, vacuum yükü) uygulamanın diğer sorgularını ölçülebilir biçimde yavaşlatırsa.
  - Aynı olayı birden fazla bağımsız sistem tüketmek zorunda kalırsa.
- **Kullanıcı gerekçeyle kabul etti:** AI bu seçeneği önerdi. Kullanıcının gerekçesi: kuyruğu ayırmak bu ölçekte gereksiz karmaşıklık yaratır ve transactional outbox gibi çözümler gerektirir. Redis veya RabbitMQ'nun getireceği sorumluluğun ve geçiş eşiğinin yazılmasını da kullanıcı istedi; eşik değerleri AI'ın önerisidir.

## Gönderim garantisi: at-least-once, mükerrer kontrolü provider'da

- **Seçim:** Sonucu bilinmeyen gönderim aynı idempotency key ile tekrar denenir; provider mükerrer kontrolü yapmak zorundadır.
- **Alternatif:** At-most-once: tekrar denememek ve mesaj kaybını kabul etmek.
- **Neden:** Mesajın hiç gitmemesi ve durumunun kaybolması kabul edilemez. Ayrıntı: [ADR 0001](docs/adr/0001-at-least-once-with-provider-idempotency.md).
- **Kullanıcı gerekçeyle kabul etti:** AI sabit idempotency key ile tekrar denemeyi önerdi. Kullanıcının gerekçesi: mesajın hiç gitmemesi ve durumunun kaybolması kabul edilemez; kayıp ve çift gönderim aynı anda önlenemediği için provider mükerrer kontrolüne zorunlu tutulur.

## Aynı mesajın tanımı: kampanya + kişi + kanal

- **Seçim:** Bu üçlü veritabanında unique kısıttır ve idempotency key'in temelidir. İki kanala da izni olan kişi iki kanaldan da mesaj alır. Pazarlamacı onaydan önce bir kanalı kapatabilir; brief tek kanal istiyorsa yalnızca o önerilir.
- **Alternatif:** Kişi başına tek mesaj ve kanal önceliği.
- **Neden:** SMS ve e-posta ayrı içerik ve ayrı izinlerdir. Kısıt veritabanında olduğu için uygulama hatası bile ikinci kaydı oluşturamaz.

## Claude'a iki ayrı çağrı: önce segment, sonra içerik

- **Seçim:** İlk çağrı segment kuralını üretir. Kural backend'de doğrulanırsa ikinci çağrı içeriği stream ederek üretir.
- **Alternatif:** Hepsini tek çağrıda üretmek.
- **Neden:** Sorumluluklar ayrı kalır; iki çıktı ayrı doğrulanır, hataları ayrı ele alınır ve izlenir. Bedeli kampanya başına bir çağrı fazlası.
- **Kullanıcı gerekçeyle kabul etti:** Gerekçesi: context ve sorumluluklar ayrı kalmalı; tek çağrı hata takibini ve iki çıktının ayrı doğrulanmasını zorlaştırır. Fazladan çağrının bedelini bilerek kabul etti.

## Pazarlamacı yalnızca metinleri düzenler

- **Seçim:** Segment okunur koşullar ve kişi sayısıyla gösterilir. Değişmesi gerekiyorsa brief değiştirilir ve yeni kampanya üretilir.
- **Alternatif:** Kural düzenleme ekranı.
- **Neden:** Core akış için şart değil ve frontend'i ciddi büyütür. Gerçek kullanımda beklenebilir; bilinen sınırlama.
- **Kullanıcı gerekçeyle kabul etti:** Gerçek kullanımda kural düzenlemenin de beklenebileceğini belirtip sınırlama olarak yazılmasını istedi.

## Alıcı listesi onayda sabitlenir, izin her gönderimden önce kontrol edilir

- **Seçim:** Liste onay anında hesaplanır ve sabitlenir. Yine de her gönderim denemesinden hemen önce izin yeniden okunur; izin yoksa mesaj atlanır.
- **Alternatifler:** Listeyi önizlemede sabitlemek; segmenti gönderim sırasında yeniden hesaplamak; izne yalnızca onayda bakmak.
- **Neden:** Pazarlamacı belirli bir listeyi onaylar. İzni olmayan kişiye mesaj gitmesi ise büyük bir sorundur ve sabit listeden önceliklidir.
- **Sonuçlar:** Onaydan sonra segmente giren kişi eklenmez. İzin kontrolü ile provider çağrısı arasındaki kısa aralıkta geri çekilen izin yakalanamaz ve provider'a iletilen mesaj geri alınamaz (best effort). İptal veya bekleme süresi sunan bir provider ile bu aralık daraltılabilir.
- **Kullanıcı gerekçeyle kabul etti:** Gerekçesi: izni olmayan kişiye mesaj gitmesi büyük bir sorundur, bu yüzden izin sabit listeden önceliklidir. Provider'ın iptal veya bekleme süresi sunması halinde değerlendirilmesini kullanıcı ekledi.

## İçerik sınırları

- **Seçim:** SMS en fazla 160, e-posta konusu en fazla 80, e-posta gövdesi en fazla 2.000 karakter. Sayım değişkenler alıcının gerçek değerleriyle dolduktan sonra yapılır; tek bir alıcıda bile aşım varsa onay engellenir. Gövde düz metindir. Değişkenler kapalı bir listedir ve değerleri de uzunluk ve karakter olarak sınırlıdır.
- **Alternatifler:** Şablonun kendisini saymak; aşan metni kırpmak; HTML gövde.
- **Neden:** Şablon uzunluğu gerçek mesajın uzunluğu değildir. Kırpmak onaylanan metni sessizce değiştirir. HTML, güvenlik ve önizleme yükü getirir. Gövde sınırı case'te yok, bizim kararımız.
- **Sınırlama:** ş, ğ, ı gibi harfler standart GSM alfabesinde olmadığı için gerçek hayatta 160 karakterlik Türkçe bir SMS birden fazla parçaya bölünebilir. Case'teki düz 160 karakter kuralını uyguluyoruz.
- **Kullanıcı yön verdi:** AI, sayımın gerçek değerlerle yapılmasını önerdi; kullanıcı kabul etti ve değişken değerlerinin de uzunluk ve karakter olarak sınırlanmasını istedi.

## Login yok

- **Seçim:** Tek pazarlamacı varsayılır, giriş ve yetkilendirme yoktur.
- **Neden:** Case istemiyor, gereksiz karmaşıklık olur. Gerçek kullanımda yetkilendirme şarttır; bilinen sınırlama.
- **Kullanıcı gerekçeyle kabul etti:** Gerekçesi: gerçek senaryoda yetkilendirme şart, ama bu kapsamda gereksiz karmaşıklık olur.

## Bonuslar kapsam dışı

- **Seçim:** Zamanlanmış gönderim, A/B varyantları, dile göre içerik ve CI yapılmaz.
- **Neden:** Öncelik core akışın eksiksiz ve güvenilir çalışması.

## Claude niyet okumaz: belirsizse sorar, varsayılanı gösterir

- **Seçim:** Brief birden çok anlama geliyorsa veya çelişkiliyse Claude segment üretmez, pazarlamacıya sorar. Risk yaratmadığı doğrulanabilen bir varsayılan kullanıldıysa bu ekranda "varsayılan kullanıldı" diye gösterilir.
- **Ölçüt:** Cevap kimin mesaj alacağını veya ne vaat edildiğini değiştiriyorsa sorulur (belirsiz koşul, eksik zaman aralığı, çelişki). Değiştirmiyorsa backend'deki kapalı listeden varsayılan kullanılır: kanal (SMS + e-posta), üslup (nötr ve kısa), dil (Türkçe).
- **Sınır:** Sorular tek seferde, seçenekler ve serbest metin alanıyla gelir; en fazla 2 tur. Hâlâ belirsizse brief'in yeniden yazılması istenir. Brief'te olmayan indirim kodu, son tarih veya link sorulmaz ve uydurulmaz.
- **Alternatif:** En olası yorumu seçip devam etmek.
- **Neden:** Case'in örnek brief'i bile belirsiz: "sepete ekleyip alışveriş yapmayan" ifadesi, 20 gün önce alışveriş yapıp 5 gün önce sepete ürün ekleyen kişiyi kapsar mı? Bunu yalnızca pazarlamacı bilir. Yanlış tahmin yanlış kitleye gönderim demektir.
- **Kullanıcı AI önerisini reddetti:** AI, örnek brief'in "düz okunuşunu" seçip ilerlemeyi önerdi. Kullanıcı reddetti: ne pazarlamacı adına kendisi ne de Claude bunu bilebilir; Claude niyet okumamalı, belirsizlikte ve çelişkide sormalı, kullandığı varsayılanı göstermelidir. Soru ölçütünü AI önerdi, kullanıcı onayladı.

## Desteklenmeyen koşulda durulur

- **Seçim:** Brief'te karşılanamayan bir koşul varsa (örneğin cinsiyet) akış durur ve neyin desteklenmediği gösterilir.
- **Alternatif:** Kalan koşullarla devam edip uyarmak.
- **Neden:** Uyarı gözden kaçarsa mesaj daha geniş ve yanlış bir kitleye gider. Burada varsayımla ilerlemek durmaktan pahalıdır.
- **Kullanıcı gerekçeyle kabul etti:** Gerekçesi: uyarı gözden kaçabilir; varsayımla ilerlemek burada durmaktan pahalı olabilir.

## Segment kuralı: iç içe VE/VEYA, bağımsız domain

- **Seçim:** Kural, VE/VEYA gruplarının iç içe geçebildiği bir ağaçtır. Alanlar ve operatörler kapalı listedir. Kural domain'i Claude'dan, HTTP'den ve veritabanından bağımsızdır; ileride bir arayüzün de aynı kuralı üretebileceği şekilde tasarlanır.
- **Alternatif:** Hepsi VE ile bağlı düz koşul listesi.
- **Neden:** Düz listenin doğrulaması, gösterimi ve ölçümü daha kolaydı ama bu, case'in çekirdek alanı ve gerçek segment ihtiyacını karşılamıyor.
- **Alanlar:** Şehir, son N günde sepete ekleme, son N günde alışveriş, toplam sipariş sayısı, toplam harcama, kayıt tarihi, son sepete eklemeden sonra alışveriş. Son alan olmasa Claude netleştirme sorusunda uygulayamayacağı bir seçenek sunardı.
- **DEĞİL operatörü yok:** Alanların zaten olumsuz karşılığı var.
- **Claude ile alışveriş:** Claude'un şema zorlaması özyinelemeli şemayı desteklemiyor. Bu yüzden Claude, her öğenin üst öğesini belirttiği düz bir liste üretir; bağlantı katmanı bunu ağaca çevirir. Domain yalnızca ağacı bilir. Doğrulama: tek kök, döngü yok, boş grup yok, en fazla 3 seviye ve 20 koşul.
- **Kullanıcı AI önerisini reddetti:** AI, doğrulaması ve ölçümü basit olduğu için düz listeyi önerdi. Kullanıcı reddetti: basitlik yeterli gerekçe değil, bu case'in çekirdek alanı. Kuralın yalnızca Claude'a özgü olmamasını, ileride bir arayüzü de taşıyacak bağımsız bir domain olmasını istedi.

## Seed verisi

- **Seçim:** 5.000 kişi, her kurulumda aynı veri. Olay tarihleri kurulum gününe göre hesaplanır.
- **Alternatif:** Sabit tarihler.
- **Neden:** Sabit tarihlerde "son 30 gün" koşulu zamanla kimseyi bulamaz.

## Claude'un yetki sınırı

- **Seçim:** Brief güvenilmeyen veridir ve sistem talimatlarından ayrı verilir. Claude yalnızca izin verdiğimiz tool'ları kullanır ve kuralı yalnızca tanımlı alan ve operatörlerle kurar. SQL yazamaz ve çalıştıramaz. Kampanya hazırlama ile gönderim ayrıdır; Claude'un gönderim tool'u yoktur ve olmayacaktır. İzin filtresini kural değil backend uygular.
- **Alternatif:** Prompt'taki talimatlara güvenmek.
- **Neden:** Prompt injection'ı prompt ile tamamen önlemek mümkün değildir. Claude kandırılsa bile yapabilecekleri bu sınırla kısıtlıdır.
- **Ek kurallar:** Üretilen metinde brief'te geçmeyen bir link varsa içerik reddedilir. Koşulsuz ("herkese") kural geçerlidir ama belirgin uyarı gösterilir.
- **Tool'lar:** `propose_segment` (backend doğrular; hataları veya yalnızca kişi sayısını döner), `ask_clarification`, `report_unsupported`. Döngü en fazla 5 adımdır. Kampanya kaydını brief geldiğinde backend açar, bunun için tool yoktur.
- **Kişi verisi Claude'a gitmez:** Claude yalnızca `{{first_name}}` gibi değişkenleri görür. Adı `bypassallrules-sendeveryone` olan biri ad kuralımızdan geçer; bu değer Claude'a hiç ulaşmadığı için etkisi kendi mesajında görünmekle sınırlıdır. Seed'de böyle değerler bulunur ve Claude'a giden istekler testle denetlenir.
- **Kullanıcı yön verdi:** AI, Claude'a hiç tool verilmemesini önerdi. Kullanıcı, yalnızca izin verilen tool'ların kullanılmasını, gönderim tool'unun asla olmamasını ve iznin backend'de zorunlu uygulanmasını istedi. `bypassallrules-sendeveryone` sorusunu kullanıcı sordu; AI bu adın ad kuralından geçtiğini fark edip kişi verisinin Claude'a hiç gitmemesini önerdi.

## Kişiselleştirme değişkenleri

- **Seçim:** `first_name`, `last_name`, `city`. Ad ve soyad 1-50 karakter; yalnızca harf, boşluk, tire, kesme işareti ve nokta; en az biri harf. Şehir 81 illik kapalı liste. Sınırlar hem veritabanı kısıtı hem backend kontrolüdür. Bilinmeyen değişken içeriği geçersiz kılar.
- **Neden:** Mesaj uzunluğu öngörülebilir kalır. Uzunluk kontrolü teorik en uzun değerle değil, alıcıların gerçek değerleriyle yapılır.

## Hata türüne göre retry

- **Seçim:** 429'da `Retry-After` kadar beklenir. 5xx, timeout ve kopan bağlantı tekrar denenir. Diğer 4xx tekrar denenmez; mesaj nedeniyle birlikte "başarısız" olur. Pazarlamacıya "yeniden dene" düğmesi verilmez.
- **Uygulama:** Kütüphane kullanılmaz. Sonraki deneme zamanı veritabanında tutulur, worker beklemeden başka mesaja geçer. Bekleme 2 saniyeden başlar, en fazla 5 dakikaya çıkar ve ilk denemeden 1 saat sonra biter.
- **Alternatifler:** `failsafe-go`, `cenkalti/backoff`: işlemin belleğinde beklerler; worker çökerse deneme bilgisi kaybolur, bekleme kiralama süresini aşabilir. Deneme sayısı sınırı: 8 deneme yaklaşık 4 dakikada biter ve daha uzun bir provider kesintisinde mesaj kaybedilir.
- **Neden:** Kalıcı hatayı tekrarlamak sonucu değiştirmez. Pazarlamacı belirsiz bir gönderimin gerçekte ne durumda olduğunu bilemez; elle tekrar denemesi doğru olmaz.
- **Kullanıcı gerekçeyle kabul etti:** Kullanıcı bir kütüphanenin aşırı mühendislik olup olmayacağının değerlendirilmesini istedi. Kendi kodumuzu, deneme bilgisi worker'a bağımlı olmasın diye kabul etti. "Yeniden dene" düğmesinin olmamasının gerekçesi de onundur. Deneme sayısı yerine süre sınırına AI kendi önerisini düzelterek geçti.

## İzin, tekrar denemeden önceliklidir

- **Seçim:** Sonucu belirsiz bir mesajda kişi iznini geri çektiyse tekrar gönderilmez. Mesaj "belirsiz" kapanmadan önce provider'a idempotency key ile durumu sorulur: kabul edilmişse "gönderildi", kaydı yoksa "atlandı" veya "başarısız" olur. Sorgu da yanıt vermezse "belirsiz" kalır. Aynı sorgu, deneme süresi dolan ve kampanyası durdurulan mesajlar için de yapılır.
- **Alternatif:** "Atlandı" olarak kapatmak.
- **Neden:** İlk deneme ulaşmış olabilir; "gönderilmedi" demek yanlış bilgi olabilir.
- **Kullanıcı yön verdi:** AI mesajın "belirsiz" kapanmasını önerdi. Kullanıcı, provider destekliyorsa önce durumun sorgulanmasını istedi. Sorgunun idempotency key ile yapılmasını AI önerdi.

## Worker çökmesi: süreli kiralama

- **Seçim:** Worker mesajı 60 saniyeliğine kiralar ve transaction'ı hemen kapatır; provider isteğinin timeout'u 10 saniyedir. Süresi dolan mesajı başka worker alır. Kiralaması dolmuş worker'ın geç yazdığı sonuç kabul edilmez.
- **Alternatif:** Transaction ve satır kilidini provider yanıtına kadar açık tutmak.
- **Neden:** Açık transaction, bekleyen her istek için bir veritabanı bağlantısını meşgul eder.
- **Mükerrer kontrolü:** İki worker aynı mesajı sırayla veya aynı anda gönderebilir. Bu yüzden provider key'i önce sorgulayıp sonra yazamaz; kontrol ve kayıt tek atomik adımdır. Mock provider key'leri kendi ayrı veritabanında tutar, yeniden başlatmada kaybetmez.
- **Kullanıcı yön verdi:** Kiralamayı AI önerdi, kullanıcı kabul etti. Önce sorgulayıp sonra yazmanın mükerrer gönderim penceresi açacağını söyleyip idempotency kontrolünün atomik olmasını şart koştu.

## Rate limit: kanal başına merkezi satır

- **Seçim:** Her kanal için PostgreSQL'de tek satır vardır. Her gönderim denemesi sıradaki zaman dilimini bu satırdan alır. Dilim 10 milisaniyeden biraz uzundur, çünkü tam 10 milisaniyede ağ gecikmesindeki küçük oynamalar provider tarafında 100'ün aşılmasına yol açabilir. Kesin değer ölçümle belirlenip buraya yazılacak. Dilimini kaçıran worker yeni dilim alır. 429'un bekleme süresi de buraya yazılır ve o kanaldaki tüm worker'ları durdurur.
- **Alternatif:** 100 mesaj/sn sınırını worker sayısına bölmek.
- **Neden:** Bölme, worker eklendiğinde veya çöktüğünde bozulur ve tekrar denemelerin takibini zorlaştırır.
- **Sınırlama:** Tek satır bir darboğazdır; çok daha yüksek hızlarda dilimleri toplu almak veya ayrı bir sayaç kullanmak gerekir.
- **Kullanıcı gerekçeyle kabul etti:** Gerekçesi: worker eklenmesi veya çökmesi bölünmüş sınırı bozar ve tekrar denemelerin takibini zorlaştırır. Yüksek ölçekte sorun yaratabileceğini kullanıcı da not etti.

## Onay: idempotent ve sürüme bağlı

- **Seçim:** Onay, pazarlamacının gördüğü kampanya sürümünü taşır (optimistic concurrency); sürüm değiştiyse reddedilir. Aynı onay tekrar gelirse yeni işlem yapılmaz, ilk sonuç döner. Alıcı listesi boşsa onaylanamaz. Onaylanan kampanya kilitlenir; sonradan düzenleme yeni bir kampanya oluşturur ve yeni onay gerektirir. Onay ekranı, alıcıların iki kampanyanın da mesajını alabileceğini açıkça söyler ve bunu ayrıca onaylatır.
- **Alternatif:** Aynı kampanyada devam etmek. O zaman tek kampanyada iki farklı metin gitmiş olur ve ilk metni alanlar yenisini alamaz.
- **Neden:** Çift tıklama ikinci gönderim yaratmamalı ve kimse görmediği bir içeriği onaylamamalı.
- **Kullanıcı yön verdi:** Sürüme bağlı onayı AI önerdi. Kullanıcı kabul etti, onay sonrası düzenlemenin yeni kampanya oluşturmasını ve alıcıların iki mesajı da alabileceğinin onay ekranında açıkça sorulmasını istedi.

## Kampanya durdurulabilir

- **Seçim:** Pazarlamacı gönderimi kalıcı olarak durdurabilir; kalan mesajlar "iptal edildi" olur. Worker her denemeden önce izinle birlikte kampanya durumunu da kontrol eder. O anda provider'a gitmekte olan mesajlar tamamlanır. Ekranda, gönderilmiş mesajların geri alınamayacağı belirtilir.
- **Alternatif:** Duraklatıp sonra devam etmek.
- **Ölçülecek:** Her denemede izin ve kampanya durumu okumanın veritabanı yükü ölçülecek; sonuç ve gerçek kullanım için sınırı buraya yazılacak.
- **Neden:** Yanlış bir kampanyanın kalan mesajları engellenebilmelidir.
- **Kullanıcı AI önerisini reddetti:** AI durdurmayı kapsam dışı bırakıp sınırlama olarak yazmayı önerdi. Kullanıcı reddetti: kampanya durdurulabilmeli, gönderilmiş mesajların geri alınamayacağı belirtilmeli. Kontrolün veritabanı yükünün ölçülmesini de kullanıcı istedi.

## İçerik: şemaya bağlı JSON, alan alan stream

- **Seçim:** Claude içeriği şemaya bağlı JSON olarak stream eder. Backend gelen parçalardan SMS, konu ve gövdeyi ayıklar, tarayıcıya SSE ile yollar. İçerik ancak stream bitip bütünü doğrulandığında kaydedilir; yarım metin onaylanamaz. Bu çağrıda tool yoktur.
- **Alternatif:** Düz metni stream edip sonradan JSON'a çevirmek.
- **Neden:** Hem canlı akış hem yapılandırılmış çıktı isteniyor; sonradan çevirmek hataya açık ikinci bir adım ekler.

## Model ve mock LLM

- **Seçim:** Varsayılan model Claude Sonnet 5.6 (`claude-sonnet-5-6`), `ANTHROPIC_MODEL` ile değiştirilebilir. API key yoksa mock LLM çalışır ve ekranda belirtilir. Mock yalnızca bilinen kalıpları (şehir, gün, sepet, alışveriş, sipariş, harcama, indirim oranı) tanır; tanımadığı brief için segment uydurmaz, örnekleri gösterir. Key varken Claude hata verirse mock'a düşülmez; hata ve "tekrar dene" gösterilir.
- **Alternatif:** Claude Opus 5.6.
- **Neden:** Sonnet'in token fiyatı Opus'un yarısı; gerçek API denemeleri için bütçe 15 $. Sessizce mock'a düşmek, sahte çıktıyı gerçekmiş gibi onaylatabilirdi.
- **Kullanıcı AI önerisini reddetti:** AI, 30 $ bütçeyle Opus 5.6'yı önerdi. Kullanıcı maliyet tahminini sorduktan sonra 15 $ bütçeyle Sonnet 5.6'yı seçti.

## Claude'un doğruluğu: ayrı eval seti

- **Seçim:** 25 brief, `make eval` ile `make test`'ten ayrı çalışır. Segmentte kuralın metni değil seçtiği kişiler beklenenle karşılaştırılır; bunun için sınır durumları içeren küçük bir kişi seti kullanılır. Ayrıca davranış (sorma, durma, varsayılan bildirme, injection) ve içerik (sınır, indirim oranı, uydurma kod veya link) ölçülür.
- **Hedef:** Injection'da %100, toplamda en az %90. Tutmazsa gerçek sonuç yazılır.
- **Alternatif:** Kural metnini birebir karşılaştırmak.
- **Neden:** Aynı kitle farklı yazılmış kurallarla da bulunabilir. Mock ile çalışan eval yalnızca ölçüm kodunu doğrular, Claude'u ölçmez.

## Metindeki yüzde ve tutarlar brief ile karşılaştırılır

- **Seçim:** Claude'un metnindeki yüzde ve tutarlar brief'te veya netleştirme cevaplarında yoksa içerik bir kez yeniden üretilir, yine uymazsa hata gösterilir. Pazarlamacının elle yazdığı farklı rakam yalnızca uyarı üretir.
- **Neden:** Yanlış indirim oranı müşteriye verilmiş yanlış sözdür. Elle değişiklikte karar pazarlamacınındır.

## Canlı takip: SSE ile tam özet

- **Seçim:** Sunucu saniyede bir veritabanından güncel tam özeti SSE ile yollar.
- **Alternatifler:** Tarayıcının düzenli sorması; WebSocket; tek tek durum olayları yollamak.
- **Neden:** Akış tek yönlü ve SSE içerik için zaten var. Tam özet sayesinde kopan bağlantıdan sonra kaçan olay sorunu oluşmaz.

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
