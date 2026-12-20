# Uptime Kuma Remote Probe

<p align="center">
  <a href="https://github.com/bmericc/uptime-kuma-remote-probe/actions/workflows/ci.yml"><img src="https://github.com/bmericc/uptime-kuma-remote-probe/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/bmericc/uptime-kuma-remote-probe/actions/workflows/codeql.yml"><img src="https://github.com/bmericc/uptime-kuma-remote-probe/actions/workflows/codeql.yml/badge.svg" alt="CodeQL"></a>
  <a href="https://scorecard.dev/viewer/?uri=github.com/bmericc/uptime-kuma-remote-probe"><img src="https://api.scorecard.dev/projects/github.com/bmericc/uptime-kuma-remote-probe/badge" alt="OpenSSF Scorecard"></a>
  <a href="https://github.com/bmericc/uptime-kuma-remote-probe/actions/workflows/release.yml"><img src="https://img.shields.io/github/actions/workflow/status/bmericc/uptime-kuma-remote-probe/release.yml?label=release&logo=github" alt="Release workflow"></a>
  <a href="https://github.com/bmericc/uptime-kuma-remote-probe/releases/latest"><img src="https://img.shields.io/github/v/release/bmericc/uptime-kuma-remote-probe" alt="Son sürüm"></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white" alt="Go 1.27"></a>
  <a href="https://github.com/louislam/uptime-kuma"><img src="https://img.shields.io/badge/Uptime%20Kuma-1.x%20%7C%202.x%20tested-5CDD8B" alt="Uptime Kuma 1.x ve 2.x test edildi"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0-blue" alt="GPL-3.0"></a>
  <a href="https://github.com/sponsors/bmericc"><img src="https://img.shields.io/badge/sponsor-%E2%9D%A4-ea4aaa?logo=githubsponsors" alt="Sponsor"></a>
</p>

[English](README.md) | **Türkçe**

Binary, paketler ve servis `uptime-kuma-remote-probe` adını taşır.

Go ile yazılmış, hafif bir **[Uptime Kuma](https://github.com/louislam/uptime-kuma) uzak probe'u**.
Tek statik binary + bir systemd servisi. .NET yok, Docker yok, veritabanı yok.

Her ağ konumu ("POP") için bir probe çalıştırın. Her probe merkezi Kuma'nıza giriş yapar, **kendi adıyla etiketlenmiş Push monitor'ları** okur, kontrolleri yerelde çalıştırır ve sonuçları Kuma'nın Push API'siyle geri bildirir. Yeni bir hedef eklemek için ajana dokunmak gerekmez: Kuma panelinde bir monitor oluşturur veya düzenlersiniz.

```
        POP ankara-pop01                          merkezi Uptime Kuma
   ┌───────────────────────────┐   Socket.IO (giden, giriş + monitor listesi)
   │ uptime-kuma-remote-probe  │ ──────────────────────────────────────────▶
   │ http/tcp/icmp/dns/tls     │   GET /api/push/<token>?status&msg&ping (giden)
   └───────────────────────────┘ ──────────────────────────────────────────▶
```

**Probe Kuma'ya bağlanır; Kuma probe'a hiç bağlanmaz.** POP üzerinde hiçbir şey dinlemez, bu yüzden probe'lar NAT/güvenlik duvarı arkasında çalışır: yalnızca Kuma'ya giden HTTPS yeterlidir.

> Proje durumu: v0.1.2. Uptime Kuma ile bağlantısı yoktur.
>
> Adlandırma: v0.1.0 binary, paket, servis ve dizinler için kısa `kuma-probe` adını kullandı. **v0.1.1**'den itibaren her şey `uptime-kuma-remote-probe` adını taşır (v0.1.0 olduğu gibi yayında kalır). İki paket birbiriyle çakışır; yenisini kurmadan önce `kuma-probe`'u kaldırın.

## Kontrol türleri

| `Type` etiketi | Ne yapar | Kuma'ya bildirilen gecikme (`ping`, **milisaniye**) |
|---|---|---|
| `Http` | metot, beklenen durum kodları, isteğe bağlı anahtar kelime eşleşmesi, sınırlı yönlendirme | isteğin tamamlanma süresi |
| `Tcp` | `Address:Port` adresine TCP bağlantısı | bağlanma süresi |
| `Ping` | `Count` kadar ICMP echo (varsayılan 3), IPv4/IPv6 | ortalama RTT; Kuma'nın Push API'sinde kayıp alanı olmadığından **paket kaybı mesaja yazılır** (`packet loss 33% (2/3)`) |
| `Dns` | seçilebilir resolver ve kayıt türüyle sorgu (A, AAAA, CNAME, MX, NS, TXT), isteğe bağlı beklenen değer | sorgu süresi |
| `Certificate` | TLS el sıkışması + sertifikanın kalan gün kontrolü | el sıkışma süresi (kalan gün mesajda) |

TLS doğrulaması **varsayılan olarak açıktır**; yalnızca monitor bazında `IgnoreSSL=True` ile kapatılır. Kabuk komutu kontrolü ve uzaktan kod çalıştırma yoktur.

## Kuma paneli: monitor'lar ve etiketler

Her kontrol için **Push** türünde bir monitor oluşturun, sonra etiketleri ekleyin. Etiket **adları büyük/küçük harfe duyarsızdır**; sözleşme referans projeyle uyumludur ([Atıf](#atıf) bölümüne bakın).

| Etiket | Zorunlu | Örnek | Anlamı |
|---|---|---|---|
| `Probe` | evet | `ankara-pop01` | ajanın config'indeki `probe.name` ile aynı olmalı |
| `Type` | evet | `Http` | `Http`, `Tcp`, `Ping`, `Dns`, `Certificate` |
| `Address` | evet | `https://example.com` | Http için URL, diğerleri için host/IP |
| `Port` | Tcp | `22` | |
| `Method` | hayır | `GET` | Http metodu (varsayılan GET) |
| `Keyword` | hayır | `OK` | Http: gövde bunu içermeli |
| `ExpectedStatus` | hayır | `200-299,301` | Http (varsayılan `200-299`) |
| `IgnoreSSL` | hayır | `True` | sertifika doğrulamasını atla (varsayılan `False`) |
| `CertificateExpiration` | hayır | `14` | Certificate: en az kalan gün (varsayılan 7) |
| `IPVersion` | hayır | `4` / `6` | adres ailesini zorla |
| `Timeout` | hayır | `5` | saniye, kontrol başına |
| `Count`, `MaxLoss` | hayır | `5`, `20` | Ping: paket sayısı; tolere edilen kayıp % (varsayılan: herhangi bir cevap varsa up) |
| `Resolver`, `RecordType`, `Expect` | hayır | `1.1.1.1`, `MX`, `mail.` | Dns |

Örnekler

* HTTP: `Probe=ankara-pop01`, `Type=Http`, `Address=https://example.com`, `Keyword=Example Domain`
* TCP: `Probe=ankara-pop01`, `Type=Tcp`, `Address=10.0.0.5`, `Port=5432`
* ICMP: `Probe=izmir-pop02`, `Type=Ping`, `Address=192.0.2.1`, `Count=5`
* DNS: `Probe=izmir-pop02`, `Type=Dns`, `Address=example.com`, `Resolver=1.1.1.1`, `RecordType=A`, `Expect=93.184`
* TLS: `Probe=ankara-pop01`, `Type=Certificate`, `Address=example.com`, `CertificateExpiration=14`

Kontrol aralığı Push monitor'un kendi **Heartbeat Interval** değeridir; probe her kontrolü `aralık - min(aralık/10, 10sn)` süresinde çalıştırır (60 sn için 54 sn), böylece heartbeat Kuma'nın penceresinin dışına düşmez. Kuma, bu aralıkta heartbeat gelmezse Push monitor'u *down* yapar; yani ölü bir POP veya kopan ağ monitor'ları kendiliğinden kırmızıya çevirir.

### Birden fazla POP

**Her POP için ayrı bir monitor oluşturun.** Bir monitor'a farklı değerli iki `Probe` etiketi koymayın: probe bu belirsiz monitor'u reddeder (iki POP tarafından güncellenirdi). Aynı `probe.name` ile iki ajan çalıştırmak merkezi koordinasyon olmadan tespit edilemez, yapmayın.

## Davranış ve garantiler

* **Senkronizasyon**: monitor listesi girişte alınır ve canlı güncellemeler (ekle/düzenle/duraklat/sürdür/sil) uygulanır; tam liste ayrıca her `sync_interval` süresinde yeniden istenir (etiket değişikliklerini göndermeyen Kuma 1.x için gerekli).
* **Kuma'ya ulaşılamıyorsa**: son geçerli yapılandırma çalışmaya devam eder (yeniden başlatmalarda da, `/var/lib/uptime-kuma-remote-probe/state.json` ile; Push token'ları içerdiği için kipi 0600). Yeniden bağlanma, jitter'lı üstel bekleme kullanır (1 sn → 5 dk).
* **Bayat veri yok**: sonuçlar ölçüldükleri anda gönderilir. Başarısız gönderim atılır, kuyruğa alınmaz ve yeniden oynatılmaz.
* **Güvenli kapanma**: Kuma `cache.max_age` (varsayılan 24 sa) süresinden uzun erişilemezse tüm kontroller durur; Kuma'nın push zaman aşımı monitor'ları down yapar.
* **Token'lar asla loglanmaz** (hata mesajları maskelenir).
* SIGTERM/SIGINT ile düzgün kapanma; `max_concurrent_checks` ile eşzamanlı kontrol sınırı.

## Desteklenen Uptime Kuma sürümleri

Socket.IO yönetim kanalı Uptime Kuma'nın **dahili, belgelenmemiş ve kararsız** bir API'sidir (resmi API değildir). Her Kuma sürümünde değişebilir. Yalnızca gerçek örnekte entegrasyon testini geçen sürümler desteklenen olarak listelenir.

| Kuma | Durum | Kanıt |
|---|---|---|
| 1.23.17 | **doğrulandı** | `louislam/uptime-kuma:1.23.17` üzerinde entegrasyon testi: giriş, monitor listesi, iki POP, çalışırken ekleme, duraklatma, sürdürme, silme, ping birimi (ms), etiket yenileme |
| 2.5.13 | **doğrulandı** | `louislam/uptime-kuma:2.5.13` üzerinde aynı test + Kuma yeniden başlatma sonrası yeniden bağlanma testi + systemd paketli çalıştırma |
| 2.5.9 | **canlıda çalışıyor** | `uptime.kalehost.net` üretim örneği; 3 POP ile günlük kullanımda, ayrı entegrasyon testi çalıştırılmadı |
| 3.0.0-beta.4 | **desteklenmiyor** | Socket.IO kanalı üzerinden ilk kurulum/giriş 1.x/2.x'teki gibi çalışmadı (referans proje "V3" için farklı, HTTP-cookie tabanlı giriş kullanır); uygulanmadı/doğrulanmadı |
| diğer 1.x/2.x | test edilmedi | büyük olasılıkla çalışır, iddia edilmez |

**Kimlik doğrulama sınırları:** probe, Kuma'nın kullanıcı adı/parola girişini kullanır. **2FA'lı hesaplar desteklenmez** (2FA'sız ayrı bir kullanıcı kullanın; probe `tokenRequired` hatasını açıkça bildirir). Bağlantı koptuktan sonra oturum yeniden giriş yapılarak kurulur; uzun ömürlü token yoktur. Başarısız girişler en sık 30 sn'de bir denenir, böylece Kuma'nın giriş sınırlayıcısı tetiklenmez. Hiçbir güvenlik kontrolü atlatılmaz.

## Kurulum (Debian/Ubuntu, Fedora/RHEL)

```sh
sudo apt install ./uptime-kuma-remote-probe_0.1.2_amd64.deb
# veya
sudo dnf install ./uptime-kuma-remote-probe-0.1.2-1.x86_64.rpm

sudoedit /etc/uptime-kuma-remote-probe/config.yaml       # kuma.url, kuma.username, probe.name
sudoedit /etc/uptime-kuma-remote-probe/credentials.env   # KUMA_PASSWORD=...
sudo systemctl enable --now uptime-kuma-remote-probe
journalctl -u uptime-kuma-remote-probe -f
```

Paketler (her GitHub release'ine `SHA256SUMS` ile birlikte eklenir):

| Biçim | Mimariler | Dosya adları |
|---|---|---|
| DEB | amd64, arm64, armhf (ARMv7) | `uptime-kuma-remote-probe_<sürüm>_amd64.deb`, `_arm64.deb`, `_armhf.deb` |
| RPM | x86_64, aarch64 | `uptime-kuma-remote-probe-<sürüm>-1.x86_64.rpm`, `.aarch64.rpm` |

`armv7hl` RPM verilmez: hedef dağıtımda doğrulanamadı. Paketler **imzasızdır** (`SHA256SUMS` ile doğrulayın); `dnf install ./dosya.rpm` çalışır, rpm 6'da doğrudan `rpm -i` için `--nosignature` gerekir.

Kurulan dosyalar: `/usr/bin/uptime-kuma-remote-probe`, `/etc/uptime-kuma-remote-probe/config.yaml`, `/etc/uptime-kuma-remote-probe/credentials.env` (0600, boş), `/usr/lib/systemd/system/uptime-kuma-remote-probe.service`, `/var/lib/uptime-kuma-remote-probe/`. Girişsiz, ayrılmış bir `uptime-kuma-remote-probe` sistem kullanıcısı oluşturulur; servis hiçbir zaman root olarak çalışmaz. Yeni kurulum **servisi başlatmaz**; `--check-config` geçene kadar unit başlamayı reddeder.

CLI: `uptime-kuma-remote-probe --config <dosya> | --check-config | --version`.

### Yükseltme / kaldırma

* Yükseltme: yeni paketi kurun; config ve parola dosyanız korunur, çalışan servis yeniden başlatılır.
* Kaldırma: servis durdurulur ve devre dışı bırakılır; config ve durum korunur (Debian) / değiştirilmişse `.rpmsave` olarak saklanır (RPM).
* `apt purge uptime-kuma-remote-probe` ayrıca `/etc/uptime-kuma-remote-probe`, `/var/lib/uptime-kuma-remote-probe` ve servis kullanıcısını siler. RPM servis kullanıcısını korur (RPM geleneği).

### Sıkılaştırma

`NoNewPrivileges`, `ProtectSystem=strict`, `ProtectHome`, `PrivateTmp/Devices`, çekirdek/cgroup/saat korumaları, `SystemCallFilter=@system-service`, ambient ve bounding yetenek olarak yalnızca `CAP_NET_RAW` (ICMP için), yazılabilir tek yer `/var/lib/uptime-kuma-remote-probe`. `systemd-analyze security` unit'i 1.8 OK olarak değerlendirir.

### Ağ güvenliği (SSRF)

Ele geçirilmiş bir Kuma hesabı probe'ları iç hedeflere yöneltebilir. `security:` bölümü kontrollerin nereye bağlanabileceğini sınırlar ve bunu **bağlantı anında, çözümlenen adres üzerinde** uygular (yönlendirmeler ve DNS rebinding de kapsanır): `blocked_cidrs` (varsayılan: bulut metadata `169.254.0.0/16`, `fd00:ec2::254/128`, `100.100.100.200/32`, link-local `fe80::/10`), isteğe bağlı `allowed_cidrs` izin listesi, `allow_private_networks` (varsayılan **true**, çünkü POP'lar normalde kendi LAN'ını izler; yalnızca internete bakan POP'lar için `false` yapın), `max_redirects`, `max_response_bytes`. Kontroller için ortam proxy'leri yok sayılır. Probe'un kullandığı Kuma hesabına mümkün olan en az yetkiyi verin.

## Yapılandırma

[`packaging/config.yaml`](packaging/config.yaml) dosyasına bakın. Gizli bilgiler yalnızca `credentials.env` ile (`KUMA_PASSWORD`). Hiçbir gerçek kimlik bilgisi dağıtılmaz.

## Sorun giderme

| Belirti | Neden / çözüm |
|---|---|
| `systemctl start` hemen başarısız | `uptime-kuma-remote-probe --check-config` neyin yanlış olduğunu söyler (boş `KUMA_PASSWORD`, hatalı URL, ...) |
| `Kuma login refused` | yanlış kimlik bilgisi veya hesapta 2FA var (desteklenmez); parolada özel karakter varsa yazımını kontrol edin |
| `connected to Kuma` ama `running=0` | `Probe=<probe.name>` etiketli aktif Push monitor yok (etiket adı/değeri eşleşmeli; POP başına bir monitor) |
| Ping monitor hep down, `cannot open ICMP socket` | paket unit'inin dışında: `CAP_NET_RAW` verin veya `net.ipv4.ping_group_range` ayarlayın |
| Monitor down, `blocked by security policy` | hedef `blocked_cidrs` içinde/`allowed_cidrs` dışında veya özel ağ ve `allow_private_networks: false` |
| `Kuma unreachable longer than cache.max_age` | tasarım gereği: kontroller durdu, Kuma POP'u down yapsın diye |
| Ara sıra `No heartbeat in the time window` | v0.1.2 öncesi sürümlerde periyot aralık + kontrol süresiydi; v0.1.2'ye yükseltin |
| Hata ayıklama | `log.level: debug`, `journalctl -u uptime-kuma-remote-probe -f` |

## Testler: gerçekten çalıştırılanlar

* Birim testleri (config, etiketler, zamanlayıcı, önbellek, SSRF koruması, HTTP/TCP/DNS/TLS/ICMP, Push URL kodlaması, backoff) `-race` ile.
* **Gerçek Uptime Kuma örnekleri** üzerinde entegrasyon testleri (yukarıdaki tablo), aynı anda iki POP, çalışırken ekleme/duraklatma/sürdürme/silme, Kuma yeniden başlatma + yeniden bağlanma (Kuma 2.5.13).
* Paket yaşam döngüsü testleri (`packaging/test/pkgtest.sh`: metadata, izinler, kurulum, servis kullanıcısı, yükseltmede config korunması, tekrarlanan kurulum, kaldırma, purge), kullanıp atılan konteynerlerde: Debian 12 (arm64 yerel, amd64 emülasyon), Ubuntu 24.04 (arm64), Fedora 45 (aarch64), Rocky Linux 9.9 (aarch64).
* Systemd işlevsel testi (`packaging/test/systemd-test.sh`): gerçek `.deb`, systemd çalıştıran ayrıcalıklı bir **konteynerde** (tam VM değil) Debian 12'ye kuruldu: yeni kurulumda başlamaz, doldurulmamış config ile başlamayı reddeder, `uptime-kuma-remote-probe` olarak yalnızca `CAP_NET_RAW` ile çalışır, ICMP + HTTP monitor'ları Kuma 2.5.13'te UP oldu, `state.json` 0600 yazıldı.
* CI bunu her push için GitHub runner'larında (x86_64 ve arm64) tekrarlar.
* Gerçek kullanım: 3 POP (amd64 × 2, armhf × 1) Kuma 2.5.9 üretim örneğine bağlı, 15 Push monitor UP.

**Test edilmeyenler / sınırlamalar:** `armhf` DEB gerçek bir ARMv7 cihazda kuruldu ve çalıştırıldı, ancak otomatik testi yok; x86_64 RPM CI'da derlenip test edilir, yerelde değil; tam VM systemd testi yok; Kuma 3.0.0-beta desteklenmez; paketler imzasız; SBOM / metrik uç noktası / SIGHUP ile yeniden yükleme henüz yok.

## Sürüm çıkarma

`vMAJOR.MINOR.PATCH` (veya `v0.2.0-rc.1` gibi SemVer ön sürüm) etiketini gönderin. `release.yml` etiketi doğrular (geçersiz etiket hata verir), testleri çalıştırır, GoReleaser ile 5 paketi üretir, metadata ve `uptime-kuma-remote-probe --version` çıktısını kontrol eder, `SHA256SUMS` yazar ve ancak ondan sonra GitHub Release'i yayınlar (önce taslak, tüm dosyalar doğrulanınca yayın). Yayınlanmış bir release asla değiştirilmez.

## Lisans

[GNU Genel Kamu Lisansı v3.0 veya sonrası](LICENSE) (GPL-3.0-or-later) ile lisanslanmıştır. Katkılar aynı lisansla kabul edilir.

## Atıf

Etiket sözleşmesi (`Probe`, `Type`, `Address`, `Port`, `Method`, `Keyword`, `CertificateExpiration`, `IgnoreSSL`), [zimbres/UptimeKumaRemoteProbe](https://github.com/zimbres/UptimeKumaRemoteProbe) ile uyumlu olacak şekilde tasarlandı (MIT Lisansı, © 2025 zimbres; `7318bebc7da0ee8acf6b17fcc605889580d9eefd` commit'inde incelendi). Bu, sıfırdan yazılmış bağımsız bir Go uygulamasıdır: o projenin kaynak kodu, geçmişi, binary'leri veya yapılandırması kopyalanmamıştır. Ayrıca [Uptime Kuma](https://github.com/louislam/uptime-kuma)'ya (MIT) teşekkürler.
