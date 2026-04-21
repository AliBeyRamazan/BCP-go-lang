# Brain AI

Brain AI sade bir chat-bot deyil. Bu layihe insan beyninin isleme prinsiplerinden ilham alan, reaktiv ve paralel emal olunan AI sistemidir. Esas fikir budur: vahid bir boyuk model her seyi tek basina hell etmir; evezine, beynin ferqli funksiyalarini temsil eden muxtelif korteksler eyni siqnal uzerinde birlikde isleyir ve yekun cavab ortaq sintezden yaranir.

Hazirki kod bazasi 7 korteksle isleyir:

1. `sensory`
2. `pattern`
3. `thinking`
4. `memory`
5. `decision`
6. `planning`
7. `regulation`

Bu o demekdir ki, sistem artiq ilkin 6-modullu konseptden bir addim ireli gedib ve ayri bir `pattern` korteksi de qazanib. Yani layihenin ruhu qorunur, amma faktiki implementasiya daha genisdir.

## Layihenin umumi meqzi

Sistemin felsefesi kollektiv idrak modelidir:

1. Istifadeci mesaj gonderir.
2. `pipeline/input_processor.go` bunu ixtisaslasmis alt-tapsiriqlara bolmeye calisir.
3. `core/router.go` butun korteksleri paralel sekilde ishe salir.
4. Her korteks oz `engine` ve `logic` qatlarinda siqnali oz prizmasindan emal edir.
5. `core/integration.go` modul neticelerini cekiler, konflikt qaydalari ve confidence esasynda birlesdirir.
6. `pipeline` feedback merhelesinde yekun cavab global yaddasa yazilir.

Bu yanasma sistemi hem daha izaholunan, hem de daha davamli edir. Cavab tek bir qara qutudan yox, bir nece koqnitiv baxisin birlikde yaratdigi neticeden dogur.

## Qovluq arxitekturasi

### `core/`

Bu qovluq merkezi idareetme qatidir.

- `router.go`
  Daxil olan `Signal` obyektini qeydiyyatda olan kortekslere paralel paylayir.
- `integration.go`
  Korteks neticelerini cekilere, latency budget-e, konflikt qaydalarina ve planning modulundan cixarilan addimlara gore `FusionResult` halina getirir.
- `router_test.go`
  Router ve integrasiya davranisinin testlerini saxlayir.

### `modules/`

Bu qovluq koqnitiv merkezlerin ozudur. Her modul eyni skeleti izleyir:

1. `cortex.go`
   Modulun xarici giris qapisi. `Process`, `Health`, `Reset` burada toplanir.
2. `engine.go`
   Modulun AI/ML ve domen mexanizmi burada yazilir.
3. `logic.go`
   Engine ile cortex arasindaki koordinasiya qati.
4. `storage.go`
   Modula aid lokal, `zstd` ile sixilmis yaddasa cixis.

#### `modules/sensory`

Gelen siqnalin qavranmasi, temizlenmesi, normalizasiyasi ve ilkin menalandirilmasi.

- Tokenization, normalization, language detection ve noise filtering edir.
- Lemmatization ve metadata cixarir.
- Girisin keyfiyyetini qiymetlendirib qalan kortekslere daha temiz kontekst verir.

#### `modules/pattern`

Semantik pattern-leri, intent-leri ve oxsar kecmis tecrubeleri taniyir.

- Hash-based embedding ve cosine similarity istifade edir.
- Multi-label intent classification edir.
- Global memory uzerinden oxsar tecrubeleri cagirir.

#### `modules/thinking`

Mentqi reasoning, transformer-uslublu dusunce izi ve izaholunan mentiq qurur.

- Low-temperature reasoning profilinden istifade edir.
- Self-consistency ve reasoning step metadata saxlayir.
- Daha deterministik ve strukturlasdirilmis cixis vermeye calisir.

#### `modules/memory`

Qlobal ve lokal yaddas menecmentidir.

- Conversation window retrieve edir.
- Token-overlap esasli axtaris aparir.
- RAG-uslublu kontekst secimi, reranking ve compression metadata-si cixarir.

#### `modules/decision`

Strateji qerar verme qatidir.

- MCDM ve RL-ilhamli metadata yaradir.
- Alternativ hereket strategiyalarini qiymetlendirir.
- Etibar heddinden yuxari strategiyani secir.

#### `modules/planning`

Secilmis istiqameti addimli hereket planina cevirir.

- Working memory penceresini istifade edir.
- Addim-addim plan yaratmaq ucun konteksti formalasdirir.

#### `modules/regulation`

Sistemin daxili homeostazini ve emosional tarazini qoruyur.

- Sentiment, emotion ve urgency skorlarini hesablayir.
- Kritik hallarda integrasiya cekilerini yeniden balanslaya bilir.
- Session daxili emosional soyuma davranisini izleyir.

### `pipeline/`

Bu qovluq girisden cixisa qeder butun data flow-u idare edir.

- `orchestrator.go`
  Butun sistemi yigir, modullari qeydiyyata alir, startup yoxlamasi edir ve yekun cavabi global yaddasa yazir.
- `input_processor.go`
  Mesaji kortekslere uygun alt-tapsiriqlara bolur. AI JSON qaytarmasa fallback rejimi ile eyni girisi butun modullara verir.
- `channels.go`
  Merheleler arasi typed channel strukturlarini saxlayir.
- `pipeline.go`
  Dord-merheleli reaktiv axini isledir:
  1. decomposition
  2. routing
  3. fusion
  4. feedback

Hazirki pipeline request-leri `SignalID` ile izleyir, timeout ve cancel hallarina reaksiya verir, paralel sorgularin neticelerini qarisdirmir.

### `pkg/`

Texniki infrastruktur ve ortaq komponentler burada yerlesir.

#### `pkg/ml`

- `gemini.go`
  Gemini client, timeout, retry ve offline simulation fallback ile.
- `inference.go`
  Lokal embedding, similarity ve model-yardimci utilitler.

#### `pkg/storage`

- `memory.go`
  Global memory store. Hem RAM daxilinde aktiv indeks saxlayir, hem de sessiya tarixcesini `data/memory/` altinda diske `zst` fayllari kimi persist edir.
- `zstd.go`
  Sixma ve acma codec-i.

#### `pkg/types`

Layihenin butun esas domen tipleri:

- `Signal`
- `ModuleResult`
- `FusionResult`
- `PlanStep`
- `BrainConfig`
- `MemoryStore`

#### `pkg/cortex`

Butun modullar ucun ortaq baza qatidir:

- lokal `zstd` yaddas
- health/reset statusu
- processing/failure sayaclari
- son aktivlik izleme

### `data/memory/`

Bu qovluq sistemin fiziki yaddas qatidir.

- `data/memory/cortex/<module>/`
  Her korteksin oz lokal, sixilmis tecrube fayllari.
- `data/memory/*.zst`
  Global sessiya yaddasi. Sistem restart olsa bele reload edile bilir.

Bu hissa artiq sadece ideya deyil; qlobal memory disk-backed sekilde yazilib yeniden oxunur.

## Proses nece isleyir

1. Siz `POST /api/chat` ile mesaj gonderirsiniz.
2. `main.go` bunu `Signal` obyektine cevirir.
3. `pipeline` request-i `SignalID` ile qeydiyyata alir.
4. `input_processor` girisi kortekslere uygun alt-tapsiriqlara bolur.
5. `router` butun korteksleri paralel sekilde isledir.
6. Her modul oz `engine` qatinda ixtisaslasmis emal aparir.
7. `integrator` neticeleri confidence, weight, latency ve urgency esasynda sintez edir.
8. `orchestrator` yekun cavabi global yaddasa yazir.
9. API istifadeciye `FusionResult` qaytarir.

## Sistem bu istiqamete ne derecede uygundur

Uygun olan hisseler:

- Paralel multi-cortex arxitekturasi var.
- `core`, `modules`, `pipeline`, `pkg`, `data/memory` bolgusu faktiki kodda movcuddur.
- Her modulda `cortex/engine/logic/storage` skeleti var.
- Lokal `zstd` yaddaşi movcuddur.
- Global memory artiq disk-backed sekilde qorunur.
- Pipeline request tracking, timeout, cancel ve feedback sync ile tam axina yaxinlasib.

Ferq olan hisseler:

- Ilkin tesvirde 6 modul deyilir, amma faktiki sistem 7 moduldan ibaretdir.
- Bazi AI qatlari tam production model deyil; bir hissesi heuristik ve development-friendly fallback-dir.
- Pattern, reasoning ve sentiment bloklari real LLM/encoder servisleri yerine hibrid lokal mexanizmlerden de istifade edir.

Yani sistem bu istiqamete umumilikde uygundur, amma tam bioloji beyin simulyasiyasi yox, onu hedefleyen modul esasli AI platformasidir.

## Ishe salmaq

```bash
go run main.go
```

Server `:8080` portunda qalxir.

Numune request:

```bash
curl -X POST http://localhost:8080/api/chat ^
  -H "Content-Type: application/json" ^
  -d "{\"message\":\"Salam, mene addimli plan qur\",\"session_id\":\"demo-1\"}"
```

## Test

```bash
go test ./...
```
