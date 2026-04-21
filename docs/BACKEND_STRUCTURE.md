# Brain AI Backend Structure

## Məqsəd

Bu sənəd `Brain AI` sisteminin backend arxitekturasını, qovluq strukturunu, əsas data flow-u, modul contract-larını, yaddaş qatlarını, MCP server hissəsini və texniki genişlənmə prinsiplərini təsvir edir.

Bu sənədin məqsədi:

1. Backend arxitekturanı yeni qoşulan developer üçün aydın göstərmək
2. Sistem daxilində hansı qatın hansı məsuliyyəti daşıdığını sabitləşdirmək
3. Gələcək refactor, scaling və domain adaptation işləri üçün texniki baza yaratmaq

## Backend Fəlsəfəsi

Backend klassik bir monolit chat API kimi qurulmayıb. Sistem `brain-inspired modular backend` prinsipi ilə qurulub:

- input vahid endpoint-dən daxil olur
- daxil olan siqnal ixtisaslaşmış koqnitiv modullara bölünür
- modullar paralel işləyir
- nəticələr mərkəzi fusion qatında sintez olunur
- meta-brain second pass ilə yekun reasoning edilir
- nəticə həm cavab, həm yaddaş, həm report, həm audit kimi saxlanılır

Bu səbəbdən backend strukturunda həm klassik API qatları, həm də AI orchestration qatları var.

## Kök Qovluq Strukturu

Backend-in əsas qovluqları:

- `core/`
- `modules/`
- `pipeline/`
- `pkg/`
- `mcp/`
- `data/`
- `docs/`

Repo kökündə isə runtime və bootstrap faylları yerləşir:

- `main.go`
- `go.mod`
- `go.sum`
- `Dockerfile`
- `docker-compose.yml`
- `Makefile`

## 1. Entry Point Layer

### `main.go`

Bu fayl backend-in əsas giriş nöqtəsidir.

Məsuliyyətləri:

- environment yüklənməsi
- runtime config qurulması
- persistent memory store yaradılması
- orchestrator və pipeline yaradılması
- HTTP server qaldırılması
- API endpoint-lərin qeydiyyatı
- MCP server-in attach olunması
- `healthz` və `readyz` endpoint-lərinin servis olunması
- successful fusion nəticələrinin `.txt` report kimi yazılması

Əsas endpoint-lər:

- `POST /api/chat`
- `GET /healthz`
- `GET /readyz`
- MCP endpoint-lər

## 2. Core Layer

`core/` qovluğu backend-in mərkəzi reasoning və koordinasiya qatıdır.

### `core/router.go`

Məsuliyyət:

- qeydiyyata alınmış modulları paralel işlətmək
- `Signal.Decomposition` daxilində həmin modula aid parçanı modula ötürmək
- hər modulun nəticəsini `map[ModuleID]ModuleResult` kimi toplamaq

Texniki xüsusiyyətlər:

- goroutine-based parallel execution
- read lock / write lock ilə module registry qorunması
- health snapshot dəstəyi

### `core/integration.go`

Məsuliyyət:

- bütün modul nəticələrini weighted şəkildə birləşdirmək
- cross-module decision enrichment tətbiq etmək
- plan çıxarmaq
- initial synthesis report yaratmaq
- meta-brain second pass çağırmaq
- final `FusionResult` qaytarmaq

Əsas konseptlər:

- module weights
- latency budget
- conflict policy
- final confidence
- plan extraction

### `core/metabrain.go`

Məsuliyyət:

- initial fusion nəticəsindən sonra ikinci reasoning pass aparmaq
- bütün modul nəticələrini və ilkin sintezi nəzərə alaraq yekun analitik cavab çıxarmaq

Bu qat sistemdə “sadə fusion” ilə “yekun ağıllı sintez” arasındakı fərqi yaradır.

### `core/cross_module.go`

Məsuliyyət:

- qərar modulunu digər modulların siqnalları ilə zənginləşdirmək

Hal-hazırda bu qat aşağıdakı siqnalları istifadə edir:

- `thinking_support`
- `thinking_consistency`
- `memory_support`
- `memory_evidence`
- `pattern_support`
- `regulation_support`
- `regulation_risk`
- `homeostasis`

### `core/report.go`

Məsuliyyət:

- initial fusion report yaratmaq
- central meta-brain final report formatını formalaşdırmaq
- confidence matrix
- risk matrix
- evidence map
- consensus overview
- disagreement map

Bu fayl backend-in cavabını sadəcə mətn yox, strukturlaşdırılmış analitik sənəd halına gətirir.

## 3. Pipeline Layer

`pipeline/` qovluğu request lifecycle idarəetmə qatıdır.

### `pipeline/orchestrator.go`

Məsuliyyət:

- sistem modullarını yaratmaq və qeydiyyata almaq
- `Router`, `InputProcessor`, `Integrator` və `MemoryStore` əlaqəsini toplamaq
- startup hadisəsini yaddaşa yazmaq
- final cavabları global memory-yə sync etmək

Bu qat “komponent assembler” rolunu oynayır.

### `pipeline/pipeline.go`

Məsuliyyət:

- request-ləri mərhələ-mərhələ işlətmək
- tracked request state saxlamaq
- timeout/cancel hallarında request lifecycle bağlamaq

Pipeline mərhələləri:

1. `stage1Decomposition`
2. `stage2Routing`
3. `stage3Fusion`
4. `stage4Feedback`

Əlavə imkanlar:

- `SubmitTracked`
- `Cancel`
- pending request map
- tenant-aware context propagation

### `pipeline/input_processor.go`

Məsuliyyət:

- istifadəçi mesajını modullara uyğun alt-tapşırıqlara bölmək
- LLM decomposition uğursuz olsa fallback decomposition vermək

Fallback decomposition hər modula ayrıca texniki instruktor verir:

- sensory üçün perception tapşırığı
- pattern üçün semantic pattern tapşırığı
- thinking üçün reasoning tapşırığı
- memory üçün retrieval tapşırığı
- decision üçün strategy tapşırığı
- planning üçün stepwise plan tapşırığı
- regulation üçün sentiment/urgency tapşırığı

### `pipeline/channels.go`

Məsuliyyət:

- pipeline mərhələləri arasında typed kanalların saxlanması

Kanallar:

- `Ingress`
- `Processing`
- `Integrated`
- `Internal`
- `Fusion`
- `Error`

## 4. Modules Layer

`modules/` qovluğu sistemin koqnitiv backend nüvəsidir.

Hal-hazırda 7 modul var:

- `sensory`
- `pattern`
- `thinking`
- `memory`
- `decision`
- `planning`
- `regulation`

Hər modul eyni arxitektura kontraktına uyğundur:

1. `cortex.go`
2. `engine.go`
3. `logic.go`
4. `storage.go`

### 4.1 Sensory Module

Funksiya:

- input normalization
- language detection
- noise filtering
- tokenization
- lemma extraction

Output:

- sensory specialist report
- language confidence
- normalized input metadata

Yazdığı yer:

- lokal cortex yaddaşı

### 4.2 Pattern Module

Funksiya:

- semantic pattern recognition
- intent classification
- similar experience retrieval

Texniki xüsusiyyətlər:

- local embedding engine
- lexical overlap fallback
- report contamination filtering
- instruction wrapper stripping

Output:

- detected patterns
- intents
- experience hits

### 4.3 Thinking Module

Funksiya:

- logical reasoning
- stepwise reasoning generation
- self-consistency scoring
- hemisphere bias təhlili

Output:

- logical report
- reasoning steps
- self-consistency score

### 4.4 Memory Module

Funksiya:

- session memory retrieve
- global memory search
- RAG-style chunk retrieval
- rerank
- compression

Texniki xüsusiyyətlər:

- session history ayrıca qaynaq kimi istifadə olunur
- global search ayrıca qaynaq kimi istifadə olunur
- chunk source metadata saxlanılır
- dedupe tətbiq olunur

Output:

- retrieved chunks
- compressed context
- retrieval sources

### 4.5 Decision Module

Funksiya:

- risk-aware strategic choice
- MCDM-style scoring
- RL-inspired confidence shaping
- uncertainty/evidence/reversibility əsaslı guardrail

Hal-hazırda analiz etdiyi əsas parametrlər:

- risk score
- urgency score
- evidence score
- uncertainty score
- reversibility score
- escalation
- guardrail reason

### 4.6 Planning Module

Funksiya:

- addımlı fəaliyyət planı yaratmaq
- working memory pəncərəsindən istifadə etmək
- execution steps çıxarmaq

Output:

- plan text
- extract olunan plan steps

### 4.7 Regulation Module

Funksiya:

- sentiment analysis
- emotion scoring
- urgency estimation
- session arousal tracking
- homeostasis balancing

Output:

- urgency score
- urgency status
- dominant emotion
- homeostasis

## 5. Shared Technical Packages

`pkg/` qovluğu backend üçün ortaq texniki infrastruktur qatıdır.

### `pkg/types`

Burada bütün əsas domen tip-ləri var:

- `Signal`
- `ModuleID`
- `ModuleResult`
- `FusionResult`
- `PlanStep`
- `BrainConfig`
- `MemoryStore`

Bu qovluq backend-in tip kontrakt mərkəzidir.

### `pkg/cortex`

Bu qovluq modullar üçün ümumi baza qatını saxlayır.

Əsas fayllar:

- `base.go`
- `contract.go`
- `report.go`

Məsuliyyətlər:

- lokal zstd storage
- health/reset state
- signal sanitization
- result finalization
- specialist report formatı

### `pkg/storage`

Bu qovluq backend-in persistent storage utilitlərini saxlayır.

Əsas fayllar:

- `memory.go`
- `zstd.go`

`memory.go` məsuliyyətləri:

- global conversation store
- disk-backed persistence
- retrieve
- lexical search
- tenant-aware isolation
- search result sanitization

### `pkg/ml`

Bu qovluq AI/ML servis qatıdır.

Əsas fayllar:

- `gemini.go`
- `inference.go`

Məsuliyyətlər:

- generation provider abstraction
- embedding provider abstraction
- local fallback logic
- cosine similarity
- runtime ML config handling

## 6. MCP Layer

`mcp/` qovluğu backend-i MCP-ready server kimi işlədən qatdır.

Əsas məsuliyyətlər:

- tool schema exposure
- resource exposure
- invoke endpoint
- auth
- policy layer
- audit integration
- tenant-aware access control

Bu qat sistemi adi chat backend-dən çıxarıb “brain-as-a-service” strukturuna yaxınlaşdırır.

## 7. Data Layer

`data/` qovluğu runtime nəticələrinin fiziki saxlandığı yerdir.

### `data/memory/`

Burada iki yaddaş növü saxlanılır:

1. Global memory
2. Local cortex memory

Global memory:

- `data/memory/<tenant__session>.zst`

Local cortex memory:

- `data/memory/cortex/<module>/<signal-id>.zstd`

### `data/reports/`

Burada son report-lar saxlanılır:

- `latest-report.txt`
- `default__<session_id>.txt`

### `data/audit/`

Burada audit log-lar saxlanılır.

Bu hissə təhlükəsizlik və traceability baxımından vacibdir.

## 8. Request Lifecycle

Bir backend request aşağıdakı tam yolu keçir:

1. `main.go` request qəbul edir
2. request `Signal` obyektinə çevrilir
3. `Pipeline.SubmitTracked(...)` çağırılır
4. `stage1Decomposition` decomposition edir
5. `stage2Routing` modulları paralel işlədir
6. `stage3Fusion` mərkəzi sintez yaradır
7. `MetaBrain.SecondPass(...)` yekun reasoning edir
8. `stage4Feedback` global memory sync edir
9. `writeTextReports(...)` report faylı yaradır
10. API cavabı client-ə qaytarılır

## 9. Security and Reliability Structure

Backend daxilində aşağıdakı sərtləşdirmələr var:

- max input size
- strict JSON decode
- panic recovery
- security headers
- request timeout
- cancel handling
- tenant isolation
- API key auth MCP üçün
- policy layer
- rate limiting
- audit trail

Bu xüsusiyyətlər backend-i sadə AI demo-dan daha ciddi servisə çevirir.

## 10. Test Structure

Backend testləri müxtəlif qatlarda paylanıb:

- core testləri
- pipeline testləri
- module testləri
- storage testləri
- ML runtime testləri
- MCP testləri

Test fəlsəfəsi:

- hər qat öz davranışını ayrıca yoxlamalıdır
- yalnız end-to-end testlərə arxalanmaq olmaz
- xüsusilə memory contamination, decision guardrail və fusion report correctness ayrıca test olunmalıdır

## 11. Genişlənmə Prinsipləri

Backend gələcəkdə genişlənəndə aşağıdakı qaydalar qorunmalıdır:

- yeni modul əlavə edilərsə `ModuleID`, orchestrator registration və integration weights yenilənməlidir
- hər yeni modul `cortex/engine/logic/storage` skeletinə əməl etməlidir
- bütün modullar `pkg/cortex` contract qatından keçməlidir
- final cavab strukturlaşdırılmış report formatını pozmamalıdır
- global memory çirklənməsinin qarşısı alınmalıdır
- report tipli nəticələr fakt tipli memory-dən ayrılmalıdır

## 12. Tövsiyə Olunan Gələcək Backend İşi

Hazırkı arxitektura güclüdür, amma daha da inkişaf etdirilə bilər:

- domain-specific retrieval corpus
- hybrid vector + lexical memory search
- streaming fusion status
- SSE/WebSocket status kanalı
- signed audit chain
- encryption-at-rest
- policy engine-in daha granular edilməsi
- session replay endpoint-ləri
- report archive API

## Nəticə

`Brain AI` backend-i klassik chatbot backend deyil. O, çoxqatlı reasoning, paralel modul emalı, mərkəzi fusion, persistent yaddaş, audit və MCP uyğunluğu olan modul əsaslı AI orchestration platformasıdır.

Bu backend-in əsas gücü budur:

- input sadədir
- daxili emal çoxqatlıdır
- nəticə izaholunandır
- yaddaş saxlanılır
- report çıxarılır
- təhlükəsizlik və tenant isolation nəzərə alınır

Qısa düstur:

`Backend = API layer + pipeline orchestration + specialist cortex modules + fusion intelligence + persistent memory + MCP control plane`
