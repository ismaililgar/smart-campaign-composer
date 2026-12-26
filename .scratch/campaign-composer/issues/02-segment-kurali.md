# 02: Segment kuralı

**What to build:** İç içe VE/VEYA koşullarından oluşan bir segment kuralı doğrulanır, okunur Türkçe koşullara çevrilir ve kaç kişiye uyduğu hesaplanır. Bu adımda Claude yoktur.

**Blocked by:** 01 (İskelet)

**Status:** ready-for-agent

- [ ] Kural domain'i Claude, HTTP ve veritabanı koduna bağımlı değildir
- [ ] Yedi alan desteklenir: şehir, son N günde sepete ekleme, son N günde alışveriş, son sepete eklemeden sonra alışveriş, toplam sipariş sayısı, toplam harcama, kayıt tarihi
- [ ] En fazla 3 seviye ve 20 koşul; boş grup, bilinmeyen alan, alana uymayan operatör ve değer reddedilir. Hata, sorunlu koşulun yerini belirtir
- [ ] Sorgu parametreli kurulur; kuraldaki hiçbir değer SQL metnine eklenmez ve bu test edilir
- [ ] İzin filtresi kuraldan bağımsız olarak her kanal için backend tarafından uygulanır
- [ ] Kişi sayısı kanal bazında ve toplam tekil kişi olarak döner
- [ ] Sınır durumları test edilir: tam 30. gün, tam eşik tutarı, hiç siparişi olmayan kişi
- [ ] 20 gün önce alışveriş yapıp 5 gün önce sepete ekleyen kişi iki farklı yorumda farklı sonuç verir
- [ ] Koşulsuz kural geçerlidir ve "herkes" olarak işaretlenir
