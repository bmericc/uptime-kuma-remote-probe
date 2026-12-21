# Uptime Kuma ile Farklı Ağlardan İzleme: Remote Probe

Uptime Kuma'yı izleme paneli olarak kullanıyordum, ancak kontroller tek bir noktadan yapılıyordu: Kuma'nın çalıştığı sunucudan. Bir hizmet o sunucudan erişilebilir görünürken başka bir ağdan erişilemiyor olabilir. Tek noktadan alınan sonuç, farklı konumlardaki gerçek durumu göstermiyordu.

İhtiyacım Uptime Kuma'yı değiştirmek değildi. Aynı paneli kullanarak kontrolleri birden fazla noktadan yapmak istedim. Bunun için her konumda çalışabilen ve sonuçlarını merkezi Kuma'ya gönderen küçük bir ajan geliştirdim: **Uptime Kuma Remote Probe**.

- **Kaynak kodları:** https://github.com/bmericc/uptime-kuma-remote-probe
- **Lisans:** GPL-3.0-or-later

![Uptime Kuma Remote Probe kapak görseli](../images/kapak-v2.png)

## Nasıl çalışıyor?

İzlemek istediğim her ağ konumunda, yani her POP'ta, bir probe çalışıyor. Probe merkezi Uptime Kuma sunucusuna bağlanıyor, kendi adına atanmış **Push monitor** listesini alıyor ve kontrolleri bulunduğu ağdan yapıyor. Sonuçları da Kuma'nın Push API'sine gönderiyor.

Örneğin Ankara'daki bir sunucuda çalışan probe ile İzmir'deki probe aynı merkezi paneli kullanabiliyor. Böylece aynı hizmete iki farklı ağdan bakmak istediğimde her konum için ayrı monitor oluşturuyorum. Monitora eklediğim `Probe` etiketi hangi ajanın kontrolü üstleneceğini belirliyor.

Probe bağlantıyı kendisi başlatıyor. Merkezi Kuma sunucusunun uzak konuma bağlanması veya probe üzerinde gelen bağlantı için port açılması gerekmiyor. NAT ve güvenlik duvarı arkasındaki makinelerde bu özellikle işe yarıyor: probe'un Kuma'ya giden bağlantı kurabilmesi yeterli.

## Kontrolleri neden Kuma panelinden tanımladım?

Her yeni hedefte uzak makineye girip yapılandırma dosyasını değiştirmek istemedim. Bu nedenle hedefleri probe'un yerel ayarlarına yazmak yerine Kuma'daki Push monitor etiketlerinden okuyorum.

Bir HTTP kontrolü için örneğin şu etiketler yeterli:

```text
Probe   = ankara-pop01
Type    = Http
Address = https://example.com
Keyword = Example Domain
```

`Probe` değeri, o konumdaki ajanın `probe.name` ayarıyla eşleşiyor. `Type` kontrolün türünü, `Address` hedefi belirliyor. `Keyword` gibi ek etiketler kontrolün davranışını ayrıntılandırıyor. Her POP için ayrı Push monitor oluşturmak gerekiyor; tek bir monitora farklı probe adları vermek belirsiz sonuç doğuracağı için ajan bunu reddediyor.

Monitor ekleme, düzenleme, duraklatma ve silme değişiklikleri çalışırken uygulanıyor. Probe ayrıca monitor listesini belirli aralıklarla yeniden alıyor. Böylece etiket değişiklikleri de zaman içinde yakalanıyor.

## Hangi kontroller var?

İlk sürümde en çok ihtiyaç duyduğum beş kontrol türünü ekledim:

- **HTTP:** Yanıt kodu, isteğe bağlı anahtar kelime ve yönlendirme kontrolü.
- **TCP:** Belirtilen adres ve porta bağlantı.
- **Ping:** IPv4 veya IPv6 üzerinden ICMP yanıtı ve paket kaybı.
- **DNS:** Seçilen resolver üzerinden A, AAAA, CNAME, MX, NS veya TXT sorgusu.
- **Certificate:** TLS bağlantısı ve sertifikanın kalan geçerlilik süresi.

Gecikme değeri Kuma'ya milisaniye olarak gönderiliyor. Ping kontrolünde paket kaybı ayrıca sonuç mesajına yazılıyor; Push API'sinde buna ayrılmış bir alan bulunmuyor. Kontrol sıklığı ise monitorun Kuma'daki heartbeat aralığından geliyor.

## Bağlantı koparsa ne olur?

Uzak konumdaki ağ veya merkezi Kuma geçici olarak erişilemez hâle gelebilir. Probe son geçerli monitor listesini yerel önbellekte tutuyor ve bağlantı kesildiğinde bu listeyle kontrolleri sürdürmeye çalışıyor. Yeniden bağlanma denemeleri artan bekleme aralıklarıyla yapılıyor.

Ölçülen bir sonucu o anda Kuma'ya gönderemezse daha sonra kuyruğu boşaltıp eski sonuçları güncelmiş gibi göstermiyor. Başarısız gönderim düşürülüyor. Kuma'ya erişilememe süresi yapılandırılmış `cache.max_age` sınırını aşarsa probe kontrolleri durduruyor; Push monitorların zaman aşımı durumu görünür kılıyor.

## Kurulum ve güvenlik

Uygulama tek bir Go binary'si olarak derleniyor. Debian/Ubuntu için DEB, Fedora/RHEL ailesi için RPM paketleri ve bir `systemd` servisi hazırlanıyor. Docker veya ayrı bir veritabanı gerektirmiyor.

Paket kurulumundan sonra Kuma adresini, kullanıcı adını ve probe adını `/etc/uptime-kuma-remote-probe/config.yaml` dosyasında ayarlıyorum. Parola ayrı, erişimi sınırlandırılmış `credentials.env` dosyasında tutuluyor. Servis başlarken yapılandırmayı kendisi doğruluyor:

```bash
sudoedit /etc/uptime-kuma-remote-probe/config.yaml
sudoedit /etc/uptime-kuma-remote-probe/credentials.env
sudo systemctl enable --now uptime-kuma-remote-probe
journalctl -u uptime-kuma-remote-probe -f
```

Servis ayrı bir sistem kullanıcısıyla çalışıyor. ICMP için yalnızca gerekli `CAP_NET_RAW` yetkisi veriliyor. TLS sertifika doğrulaması varsayılan olarak açık. Ayrıca probe'un hangi IP aralıklarına bağlanabileceği sınırlandırılabiliyor; bulut metadata ve link-local adresleri varsayılan engel listesinde. Kuma hesabı ele geçirilirse merkezden tanımlanan hedeflerin probe'un bulunduğu ağa erişebileceği düşünülerek bu ayarlar yapılmalı.

## Uyum sınırları ve testler

Burada önemli bir teknik sınır var: monitor listesini okumak için Uptime Kuma'nın belgelenmemiş Socket.IO yönetim kanalını kullanıyorum. Bu resmî ve kararlı bir API değil; Kuma sürümleriyle birlikte değişebilir.

Depodaki gerçek Uptime Kuma entegrasyon testleri **1.23.17** ve **2.5.13** sürümlerinde çalıştırıldı. 2.5.9 sürümüyle de üretim kullanımım var. Kuma 3.0.0-beta.4 desteklenmiyor. İki aşamalı doğrulama açık hesaplarla giriş de şu anda desteklenmiyor; probe için ayrı bir hesap gerekiyor.

Birim testleri kontrol türlerini, yapılandırmayı, zamanlayıcıyı, önbelleği ve ağ erişim sınırlarını kapsıyor. Entegrasyon testlerinde iki POP'un birlikte çalışması, monitor değişiklikleri ve Kuma yeniden başladıktan sonra yeniden bağlanma sınanıyor. Paketlerin kurulum ve kaldırma akışları da konteynerlerde test ediliyor.

Bu projeyle Uptime Kuma'daki tek ölçüm noktasını birden fazla ağ konumuna taşıdım. Panel merkezi kaldı; Ankara'dan, İzmir'den veya başka bir POP'tan yapılan kontrollerin sonuçları ayrı monitorlarda görülebiliyor. Böylece bir hizmetin yalnızca merkezden değil, hangi konumlardan erişilebilir olduğunu da izleyebiliyorum.

Kaynak kodları ve ayrıntılı kurulum belgeleri GitHub'da:

**https://github.com/bmericc/uptime-kuma-remote-probe**

Deneyenlerin karşılaştıkları sorunları ve geliştirme önerilerini GitHub üzerinden paylaşmaları işime yarar.

---

**Önerilen SEO başlığı:** Uptime Kuma Remote Probe ile Farklı Ağlardan İzleme

**Önerilen meta açıklaması:** Uptime Kuma Remote Probe ile HTTP, TCP, Ping, DNS ve TLS kontrollerini farklı ağ konumlarında çalıştırıp sonuçları tek panelde izleyin.

**Önerilen URL:** `/uptime-kuma-remote-probe`
