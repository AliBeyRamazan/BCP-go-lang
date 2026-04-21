# Brain AI UI Requirements

## Məqsəd

Bu sənəd `Brain AI` sistemi üçün tələb olunan istifadəçi interfeysi tələblərini təsvir edir. UI yalnız adi çat pəncərəsi olmamalıdır. O, çox-modullu beyin arxitekturasının vəziyyətini, reasoning axınını, yaddaş qatlarını, risk siqnallarını və final report çıxışını anlaşıqlı şəkildə göstərməlidir.

Bu UI iki əsas auditoriyaya xidmət etməlidir:

1. Son istifadəçi
2. Operator / administrator / analitik

Sistem Polis Akademiyası üçün elektron platformanın "beyni" kimi istifadə olunacağı üçün UI həm gündəlik istifadə, həm nəzarət, həm də audit məqsədi daşımalıdır.

## Ümumi UI Prinsipləri

- UI sadə chat görünüşündən ibarət olmamalıdır.
- İstifadəçi əsas cavabı tez görməlidir, amma istəsə reasoning və modul detalları da aça bilməlidir.
- Riskli və qeyri-müəyyən nəticələr vizual olaraq aydın seçilməlidir.
- Bütün əsas əməliyyatlar audit və trace baxımından görünə bilən olmalıdır.
- Mobil və desktop görünüşlər dəstəklənməlidir.
- Azərbaycan dili əsas dil kimi nəzərdə tutulmalıdır.
- UTF-8 tam dəstəklənməlidir.
- Giriş və cavab sahələrində encoding pozulması olmamalıdır.
- UI yüksək yüklənmə və gecikmə hallarında da vəziyyət göstəricisi verməlidir.

## Əsas UI Bölmələri

### 1. Chat / Input Panel

İstifadəçinin sistemi sorğu ilə işə saldığı əsas panel.

Tələblər:

- Böyük mətn giriş sahəsi
- `Göndər` düyməsi
- `Yeni sessiya` düyməsi
- `TXT report yarat` seçimi
- `JSON nəticə göstər` seçimi
- `Tenant ID` və `Role` üçün idarə olunan sahələr
- Uzun sorğular üçün simvol sayğacı
- Göndərilən sorğu üçün loading statusu
- Sorğu ləğv etmə düyməsi
- Əvvəlki sorğular üçün history siyahısı

Davranış:

- İstifadəçi sorğu göndərəndə request statusu görünməlidir
- Sorğu emal olunarkən hansı mərhələdə olduğu göstərilməlidir
- Timeout və ya cancel halları aydın error message ilə göstərilməlidir

### 2. Pipeline Status Panel

Sorğunun sistem daxilində keçdiyi mərhələləri göstərən panel.

Tələblər:

- `Ingress`
- `Decomposition`
- `Routing`
- `Fusion`
- `Meta-Brain Second Pass`
- `Memory Sync`
- `Report Write`

Hər mərhələ üçün:

- status: `pending`, `running`, `done`, `failed`
- latency
- timestamp
- qısa açıqlama

Vizual tələblər:

- stepper və ya timeline görnüşü
- aktiv mərhələ animasiya ilə seçilməli
- failed mərhələ qırmızı rənglə görünməli
- tamamlanan mərhələ yaşıl status almalıdır

### 3. Cortex Monitor Panel

Bu panel 7 korteksin hər birini ayrıca göstərməlidir.

Modullar:

- `Sensory`
- `Pattern`
- `Thinking`
- `Memory`
- `Decision`
- `Planning`
- `Regulation`

Hər modul kartında görünməlidir:

- modul adı
- health status
- confidence
- latency
- risk göstəricisi
- qısa summary
- `ətraflı bax` düyməsi

Ətraflı görünüşdə görünməlidir:

- tam specialist report
- metadata
- hansı input ilə işlədiyi
- hansı output qaytardığı
- lokal yaddaşa yazıldığı `signal_id`

### 4. Central Brain / Fusion Panel

Bu panel bütün modullardan gələn cavabların mərkəzi sintezini göstərir.

Göstərilməlidir:

- `Initial Fusion View`
- `Meta-Brain Final Report`
- `Conflict Policy`
- `Consensus Overview`
- `Confidence Matrix`
- `Risk Matrix`
- `Evidence Map`
- `Decision Guidance`

UI tələbləri:

- collapsed / expanded bölmələr
- matrix hissələri cədvəl kimi göstərilməli
- evidence map kliklənəndə aid modul report-u açılmalıdır
- disagreement olduqda vizual warning görünməlidir

### 5. Memory Panel

Sistemin yaddaş işini görünən edən hissə.

İki alt bölmə olmalıdır:

1. Local Cortex Memory
2. Global Memory

#### Local Cortex Memory

Göstərilməlidir:

- hər modul üçün lokal yaddaş entry sayı
- son yazılmış `signal_id`
- saxlanma yolu
- format: `.zstd`

#### Global Memory

Göstərilməlidir:

- session-based memory entries
- tenant-based ayrım
- son yazılan final response
- retrieve nəticələri
- search nəticələri

Əməliyyatlar:

- `Retrieve history`
- `Search memory`
- `View raw memory`
- `View compressed metadata`

### 6. Reports Panel

Bu panel yaradılmış report fayllarını idarə etməlidir.

Göstərilməlidir:

- `latest-report.txt`
- session-based report faylları
- yaradılma vaxtı
- session id
- tenant id
- fayl ölçüsü

Əməliyyatlar:

- report-u aç
- report-u kopyala
- report-u endir
- report-u yenilə
- report-u müqayisə et

### 7. MCP Administration Panel

Sistem MCP server kimi istifadə olunacağı üçün ayrıca admin hissə olmalıdır.

Göstərilməlidir:

- mövcud tools
- resources
- invoke log
- auth vəziyyəti
- policy rules
- rate limit vəziyyəti
- tenant-lər

Əməliyyatlar:

- tool list baxışı
- resource access trace
- invoke request history
- principal/tenant audit filter
- health status baxışı

### 8. Audit and Security Panel

Polis Akademiyası kontekstində bu panel vacibdir.

Göstərilməlidir:

- audit event siyahısı
- kim nə sorğu göndərib
- hansı tenant altında işləyib
- hansı tool çağrılıb
- hansı nəticə qaytarılıb
- rate limit hadisələri
- auth failure hadisələri

Filtrlər:

- tarixə görə
- tenant-ə görə
- session-ə görə
- principal-a görə
- action tipinə görə

## Cavab Göstərmə Tələbləri

Final cavab iki səviyyədə göstərilməlidir:

1. Qısa cavab
2. Geniş analitik report

### Qısa cavab

- istifadəçi üçün birbaşa nəticə
- əsas səbəb və nəticə
- qısa tövsiyə

### Geniş report

- Executive Context
- Initial Fusion View
- Consensus Overview
- Confidence Matrix
- Risk Matrix
- Evidence Map
- Per-Module Specialist Reports
- Final Consolidated Assessment
- Decision Guidance

## Vizual Dizayn Tələbləri

- Dizayn institusional və peşəkar görünməlidir
- Həddən artıq dekorativ olmamalıdır
- Qaranlıq və açıq tema dəstəyi olmalıdır
- Yüksək kontrast rejimi olmalıdır
- Kritik statuslar rənglə yanaşı ikon və mətn ilə də göstərilməlidir

Rəng semantikası:

- yaşıl: normal / healthy
- sarı: warning / uncertainty
- qırmızı: critical / failed / escalated
- mavi: informational / active processing
- boz: idle / no data

## UX Tələbləri

- İstifadəçi bir sorğunu verdikdən sonra cavab gələnə qədər sistemin susmaması lazımdır
- `thinking...`, `routing...`, `fusion...` kimi canlı status göstərilməlidir
- Hər modulun niyə müəyyən nəticə çıxardığı başa düşülən formada göstərilməlidir
- Çox uzun report-lar üçün anchor navigation olmalıdır
- Sadə istifadəçi üçün default görünüş yığcam olmalıdır
- Analitik istifadəçi üçün `advanced mode` olmalıdır

## Axtarış və Filtrləmə

UI daxilində aşağıdakı axtarışlar olmalıdır:

- session axtarışı
- report axtarışı
- memory axtarışı
- audit axtarışı
- module nəticə axtarışı

Filtrlər:

- tarix
- tenant
- principal
- role
- confidence range
- risk level
- module

## Error Handling UI

UI aşağıdakı halları ayrıca göstərə bilməlidir:

- decomposition failure
- routing failure
- fusion failure
- memory write failure
- report write failure
- auth failure
- MCP invoke failure
- timeout
- cancel

Hər error üçün görünməlidir:

- qısa insan dilində izah
- texniki detal
- retry imkanı
- audit trace id

## Performance Tələbləri

- İlk cavab hissi 1-2 saniyə içində verilməlidir
- Pipeline mərhələləri progress kimi görünməlidir
- Böyük report render zamanı UI donmamalıdır
- Modul panelləri lazy render ilə açılmalıdır
- History və audit list pagination ilə işləməlidir

## Access Control Tələbləri

UI rollara görə fərqli görünüşlər dəstəkləməlidir.

Minimum rollar:

- `user`
- `assistant`
- `analyst`
- `admin`

Role-based fərqlər:

- `user`: yalnız sorğu və final cavab
- `assistant`: bəzi reasoning görünüşləri
- `analyst`: memory, matrix, module detail
- `admin`: MCP, audit, auth, policy, tenant controls

## Tövsiyə Olunan Ekranlar

Minimum ekranlar:

1. `Main Brain Console`
2. `Session Detail View`
3. `Cortex Detail View`
4. `Memory Explorer`
5. `Reports Explorer`
6. `MCP Admin`
7. `Audit Dashboard`
8. `System Health Dashboard`

## API/UI Inteqrasiya Tələbləri

Frontend aşağıdakı endpoint-lərlə işləməlidir:

- `POST /api/chat`
- `GET /healthz`
- `GET /readyz`
- `GET /mcp/tools`
- `GET /mcp/resources`
- `GET /mcp/resource`
- `POST /mcp/invoke`

Əlavə olaraq UI üçün tövsiyə olunan yeni endpoint-lər:

- `GET /api/sessions`
- `GET /api/sessions/:id`
- `GET /api/reports`
- `GET /api/reports/:name`
- `GET /api/memory/search`
- `GET /api/modules/health`
- `GET /api/audit`

## Frontend Texniki Tövsiyələr

- React və ya Next.js istifadə oluna bilər
- TypeScript tövsiyə olunur
- Server state üçün React Query və ya oxşar qat faydalı olar
- Log və streaming status üçün WebSocket və ya SSE əlavə etmək məqsədəuyğundur
- Böyük cədvəllər üçün virtualized list istifadə olunmalıdır

## Non-Functional Tələblər

- Accessibility dəstəyi olmalıdır
- Keyboard navigation işləməlidir
- Screen reader uyğunluğu təmin olunmalıdır
- UTF-8 və Azərbaycan dili tam dəstəklənməlidir
- Audit görünüşü dəyişdirilə bilməyən log məntiqinə uyğun olmalıdır

## Gələcək Genişlənmə

UI gələcəkdə aşağıdakı imkanları dəstəkləyə bilməlidir:

- səs input
- şəkil input
- live reasoning stream
- multi-session müqayisə
- multi-tenant dashboard
- qərar keyfiyyəti analitikası
- insan review workflow
- feedback-based model tuning

## Nəticə

Bu sistem üçün UI yalnız mesaj göndərib cavab almaq üçün deyil, çoxqatlı AI reasoning, yaddaş, audit, risk və qərar mexanizmini görünən və idarə edilə bilən etmək üçün qurulmalıdır.

Minimum məqsəd:

- istifadəçi rahat sorğu verə bilsin
- operator sistemin necə düşündüyünü görə bilsin
- admin təhlükəsizlik və audit qatını idarə edə bilsin

Əsas prinsip budur:

`Brain AI UI = chat interface + cortex observability + memory explorer + fusion intelligence + MCP control center`
