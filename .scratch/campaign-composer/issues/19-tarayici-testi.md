# 19: Tarayıcı testi

**What to build:** Tek bir Playwright senaryosu, örnek brief'ten dashboard'a kadar tüm akışın gerçek tarayıcıda çalıştığını doğrular.

**Blocked by:** 04 (Netleştirme, varsayılan ve desteklenmeyen koşul), 07 (Düzenleme ve önizleme), 13 (Canlı dashboard)

**Status:** ready-for-agent

- [ ] Senaryo: örnek brief, netleştirme cevabı, segment, akan içerik, düzenleme, onay ve mesajların dashboard'da tamamlanması
- [ ] `make test` içinde, yalnızca Docker ile ve mock LLM kullanarak çalışır
- [ ] Sabit bekleme süresi kullanılmaz; art arda 5 çalıştırmada geçer
- [ ] Hata olduğunda ekran görüntüsü saklanır
