<div dir="rtl" markdown="1">

# راهنمای کامل Duolink

رلهٔ دو سروری برای VLESS/XHTTP با آپلود و دانلود جدا.

## این ابزار چه می‌کند؟

| گره | معمولاً کجاست | نقش |
|---|---|---|
| **upload** | ایران | آپلود کلاینت را می‌گیرد و به خارج می‌فرستد |
| **kharej** (`exit`) | خارج | دانلود را برمی‌گرداند و ترافیک را به اینترنت/پنل می‌دهد |

<pre dir="ltr" style="text-align:left">
کلاینت ──آپلود──▶ سرور ایران ══لینک خصوصی══▶ سرور خارج ──▶ اینترنت / پنل
کلاینت ◀─دانلود──────────────────────────────── سرور خارج
</pre>

## پروتکل

فقط **VLESS + XHTTP + TLS** (گواهی واقعی). Reality پشتیبانی نمی‌شود.

## پیش‌نیازها

- لینوکس با systemd
- دامنه و گواهی TLS برای هر گره (منو → ۷ TLS cert با acme.sh، یا certbot)
- برای صدور گواهی standalone: پورت ۸۰ موقتاً باز باشد
- پورت ۴۴۳ (یا پورت انتخابی) و پورت لینک خصوصی بین دو سرور

## نصب در ۳ گام

### ۱) ساخت جفت

<pre dir="ltr" style="text-align:left"><code>go build -o duolink ./cmd/duolink
./duolink init
</code></pre>

یا:

<pre dir="ltr" style="text-align:left"><code>./duolink init \
  --upload up.example.org:443 \
  --download down.example.org:443 \
  --download-name tls.example.org \
  --backhaul link.example.org:9443 \
  --out duolink-pair
</code></pre>

### ۲) انتقال

- `duolink-pair/exit/` → سرور خارج
- `duolink-pair/upload/` → سرور ایران

### ۲٫۵) گواهی TLS (acme.sh)

<pre dir="ltr" style="text-align:left"><code>sudo duolink cert issue up.example.com --email you@example.com
sudo duolink cert issue down.example.com --email you@example.com
</code></pre>

فایل‌ها: `/etc/duolink/certs/DOMAIN/fullchain.pem` و `privkey.pem`

### ۳) نصب روی هر سرور

<pre dir="ltr" style="text-align:left"><code># خارج
sudo bash /usr/local/share/duolink/node-install.sh ./exit \
  /etc/duolink/certs/down.example.com/fullchain.pem \
  /etc/duolink/certs/down.example.com/privkey.pem

# ایران
sudo bash /usr/local/share/duolink/node-install.sh ./upload \
  /etc/duolink/certs/up.example.com/fullchain.pem \
  /etc/duolink/certs/up.example.com/privkey.pem
</code></pre>

<pre dir="ltr" style="text-align:left"><code>sudo duolink status
sudo duolink
</code></pre>

منوی کنسول انگلیسی است.

## منو

| کلید | کار |
|---|---|
| 1 | ساخت جفت گره |
| 8 | اتصال اینباند پنل |
| 3 | فهرست کاربران |
| 4 | گرفتن لینک کاربر |
| 5 | افزودن کاربر |
| 6 | حذف کاربر |
| 2 | وضعیت گره |
| 7 | ظرفیت میزبان |
| 0 | خروج |

## کاربران (روی exit)

<pre dir="ltr" style="text-align:left"><code>sudo duolink user list
sudo duolink user add mina
sudo systemctl restart duolink-core
sudo duolink user link mina
sudo duolink user json mina
sudo duolink user remove mina
sudo systemctl restart duolink-core
</code></pre>

## اتصال پنل

<pre dir="ltr" style="text-align:left"><code># خارج
sudo duolink panel add /connect/shop 127.0.0.1:19101
sudo systemctl restart duolink

# ایران
sudo duolink panel add /connect/shop -
sudo systemctl restart duolink
</code></pre>

داشبورد محلی:

<pre dir="ltr" style="text-align:left"><code>ssh -N -L 19090:127.0.0.1:19080 admin@EXIT_HOST
# http://127.0.0.1:19090
</code></pre>

## عیب‌یابی

| علامت | کار اول |
|---|---|
| سرویس بالا نمی‌آید | `journalctl -u duolink -n 40` |
| فقط یک جهت کار می‌کند | مسیر هر دو گره + پورت backhaul + پشتیبانی کلاینت از `downloadSettings` |

<pre dir="ltr" style="text-align:left"><code>sudo systemctl disable --now duolink
sudo systemctl disable --now duolink-core   # فقط exit
</code></pre>

پوشهٔ تنظیمات: `/etc/duolink`  
متغیر پوشهٔ سفارشی: `DUOLINK_DIR`

</div>
