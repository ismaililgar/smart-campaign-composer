# Smart Campaign Composer

Pazarlamacının doğal dille yazdığı isteği hedef kitleye ve mesajlara çeviren, onaya sunan ve gönderimi izleten sistemin dili.

## Language

**Pazarlamacı**:
Brief'i yazan, kampanyayı inceleyip onaylayan kişi.
_Avoid_: Kullanıcı, operatör

**Kişi**:
Kampanyanın hedefleyebileceği, iletişim bilgileri ve **İzin**leri kayıtlı müşteri.
_Avoid_: Kullanıcı

**Brief**:
**Pazarlamacı**nın kampanya isteğini doğal dille anlattığı metin.
_Avoid_: Prompt, istek

**Kampanya**:
Bir **Brief**'ten doğan; bir **Segment kuralı** ve kanal içeriklerinden oluşan, onaylanınca gönderilen bütün.

**Segment kuralı**:
Hangi **Kişi**lerin hedeflendiğini tanımlayan yapılandırılmış koşullar.
_Avoid_: Sorgu, filtre

**Kanal**:
Mesajın iletildiği yol: SMS veya e-posta.

**İzin**:
Bir **Kişi**nin belirli bir **Kanal**dan mesaj almayı kabul etmesi. Her kanal için ayrıdır ve geri çekilebilir.
_Avoid_: Onay (kampanya onayıyla karışır)

**Onay**:
**Pazarlamacı**nın **Kampanya**nın gönderilmesine verdiği karar.
_Avoid_: İzin

**Alıcı listesi**:
**Onay** anında sabitlenen, **Segment kuralı**na uyan ve ilgili **Kanal**a **İzin** vermiş **Kişi**ler.
_Avoid_: Kitle, segment

**Mesaj**:
Bir **Kampanya**nın bir **Kişi**ye bir **Kanal**dan gidecek tekil gönderimi. Bu üçlü için yalnızca bir mesaj vardır.
_Avoid_: Bildirim, gönderi

**Belirsiz mesaj**:
Provider'a ulaşıp ulaşmadığı bilinmeyen **Mesaj**. Başarısız mesajdan farklıdır.

**Netleştirme sorusu**:
**Brief** birden çok anlama geldiğinde veya çeliştiğinde Claude'un **Pazarlamacı**ya sorduğu soru.

**Varsayılan**:
**Brief**'te belirtilmeyen, risk yaratmadığı için sorulmadan kullanılan ve **Pazarlamacı**ya açıkça gösterilen değer.
_Avoid_: Varsayım, tahmin

**Sürüm**:
**Kampanya**nın belirli bir andaki segment ve içerik hali. **Onay** tek bir sürüm için geçerlidir.

**Durdurma**:
Onaylanmış bir **Kampanya**nın henüz gönderilmemiş **Mesaj**larının gönderilmesini engelleme.
_Avoid_: Geri alma
