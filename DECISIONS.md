# Kararlar

Projenin ana karar belgesi: ne seçtik, hangi alternatifleri değerlendirdik, neden. Büyük ve geri dönmesi zor kararların ayrıntısı `docs/adr/` altındadır; burada kısa özet ve link bulunur.


## Backend Go, frontend Vue.js

- **Seçim:** Backend Go, frontend Vue.js.
- **Alternatif:** Backend için PHP.
- **Neden:** Kodu sahiplenmek ve yorumlayabilmek öncelikli; Go ve JavaScript aşinalığı PHP'den yüksek. Eşzamanlı worker, rate limit ve stream ihtiyacı da Go'ya uygun.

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

## Gönderim garantisi: at-least-once, mükerrer kontrolü provider'da

- **Seçim:** Sonucu bilinmeyen gönderim aynı idempotency key ile tekrar denenir; provider mükerrer kontrolü yapmak zorundadır.
- **Alternatif:** At-most-once: tekrar denememek ve mesaj kaybını kabul etmek.
- **Neden:** Mesajın hiç gitmemesi ve durumunun kaybolması kabul edilemez. Ayrıntı: [ADR 0001](docs/adr/0001-at-least-once-with-provider-idempotency.md).

## Aynı mesajın tanımı: kampanya + kişi + kanal

- **Seçim:** Bu üçlü veritabanında unique kısıttır ve idempotency key'in temelidir. İki kanala da izni olan kişi iki kanaldan da mesaj alır. Pazarlamacı onaydan önce bir kanalı kapatabilir; brief tek kanal istiyorsa yalnızca o önerilir.
- **Alternatif:** Kişi başına tek mesaj ve kanal önceliği.
- **Neden:** SMS ve e-posta ayrı içerik ve ayrı izinlerdir. Kısıt veritabanında olduğu için uygulama hatası bile ikinci kaydı oluşturamaz.

## Claude'a iki ayrı çağrı: önce segment, sonra içerik

- **Seçim:** İlk çağrı segment kuralını üretir. Kural backend'de doğrulanırsa ikinci çağrı içeriği stream ederek üretir.
- **Alternatif:** Hepsini tek çağrıda üretmek.
- **Neden:** Sorumluluklar ayrı kalır; iki çıktı ayrı doğrulanır, hataları ayrı ele alınır ve izlenir. Bedeli kampanya başına bir çağrı fazlası.

## Pazarlamacı yalnızca metinleri düzenler

- **Seçim:** Segment okunur koşullar ve kişi sayısıyla gösterilir. Değişmesi gerekiyorsa brief değiştirilir ve yeni kampanya üretilir.
- **Alternatif:** Kural düzenleme ekranı.
- **Neden:** Core akış için şart değil ve frontend'i ciddi büyütür. Gerçek kullanımda beklenebilir; bilinen sınırlama.

## Alıcı listesi onayda sabitlenir, izin her gönderimden önce kontrol edilir

- **Seçim:** Liste onay anında hesaplanır ve sabitlenir. Yine de her gönderim denemesinden hemen önce izin yeniden okunur; izin yoksa mesaj atlanır.
- **Alternatifler:** Listeyi önizlemede sabitlemek; segmenti gönderim sırasında yeniden hesaplamak; izne yalnızca onayda bakmak.
- **Neden:** Pazarlamacı belirli bir listeyi onaylar. İzni olmayan kişiye mesaj gitmesi ise büyük bir sorundur ve sabit listeden önceliklidir.
- **Sonuçlar:** Onaydan sonra segmente giren kişi eklenmez. İzin kontrolü ile provider çağrısı arasındaki kısa aralıkta geri çekilen izin yakalanamaz ve provider'a iletilen mesaj geri alınamaz (best effort). İptal veya bekleme süresi sunan bir provider ile bu aralık daraltılabilir.

## İçerik sınırları

- **Seçim:** SMS en fazla 160, e-posta konusu en fazla 80, e-posta gövdesi en fazla 2.000 karakter. Sayım değişkenler alıcının gerçek değerleriyle dolduktan sonra yapılır; tek bir alıcıda bile aşım varsa onay engellenir. Gövde düz metindir. Değişkenler kapalı bir listedir ve değerleri de uzunluk ve karakter olarak sınırlıdır.
- **Alternatifler:** Şablonun kendisini saymak; aşan metni kırpmak; HTML gövde.
- **Neden:** Şablon uzunluğu gerçek mesajın uzunluğu değildir. Kırpmak onaylanan metni sessizce değiştirir. HTML, güvenlik ve önizleme yükü getirir. Gövde sınırı case'te yok, bizim kararımız.
- **Sınırlama:** ş, ğ, ı gibi harfler standart GSM alfabesinde olmadığı için gerçek hayatta 160 karakterlik Türkçe bir SMS birden fazla parçaya bölünebilir. Case'teki düz 160 karakter kuralını uyguluyoruz.

## Login yok

- **Seçim:** Tek pazarlamacı varsayılır, giriş ve yetkilendirme yoktur.
- **Neden:** Case istemiyor, gereksiz karmaşıklık olur. Gerçek kullanımda yetkilendirme şarttır; bilinen sınırlama.

## Bonuslar kapsam dışı

- **Seçim:** Zamanlanmış gönderim, A/B varyantları, dile göre içerik ve CI yapılmaz.
- **Neden:** Öncelik core akışın eksiksiz ve güvenilir çalışması.
