[English](README.md) · **Русский** · [简体中文](README.zh-CN.md) · [Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · [Deutsch](README.de.md) · [Français](README.fr.md) · [日本語](README.ja.md)

# RTMPtoWebRTC

[![Go 1.26.0](https://img.shields.io/badge/Go-1.26.0-007d9c)](go.mod) [![MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

[Руководство](doc/guide.md) · [API](doc/api.md) · [Конфигурация](config.json) · [Compose](doc/compose.yaml) · [Загрузки v1.0.0](https://github.com/deepch/RTMPtoWebRTC/releases/tag/v1.0.0) (`./rtmptowebrtc -version`)

**Путь медиаданных** · RTMP → WebRTC · H.264 / H.265 · G.711 / Opus

Подключитесь к URL воспроизведения RTMP и раздайте поток браузерам.

Смотрите RTMP-поток в браузере через WebRTC. Один небольшой бинарный файл на
Go, без ffmpeg, без GStreamer и без перекодирования: H.264/H.265 от
публикатора уходит в браузер как есть, с задержкой меньше секунды.

> HLS, MSE, REST API и другие протоколы есть в
> [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb).

- **Мгновенный старт.** Постоянный поток хранит последний GOP, поэтому новый
  зритель получает картинку за долю секунды.
- **Видео H.264 и H.265**, **аудио G.711 и Opus** без перекодирования.
  Источник — RTMP или RTMPS (TCP).
- **Один порт в интернет.** `webrtc_port` собирает всё медиа на одном UDP-
  и TCP-порту; TURN — для самых строгих сетей.
- **Сетка, встраивание, телефон.** Все потоки на одной странице, голый плеер
  для iframe, вёрстка, которая работает на телефоне.
- **Маленький.** Один статический бинарник со встроенным интерфейсом, без cgo
  и без ffmpeg.

| Руководство | Архитектура | API |
|---|---|---|
| [установка, сеть, интерфейс, встраивание, неполадки](doc/guide.md) | [схемы потока данных, жизненного цикла и таймаутов](doc/architecture.md) | [сигнализация с примерами](doc/api.md) |

## Быстрый старт

Нужен Go 1.26 или новее (официальный тулчейн, не gccgo).

```bash
git clone https://github.com/deepch/RTMPtoWebRTC
cd RTMPtoWebRTC
# впишите RTMP play URL в config.json
go run .
```

Откройте <http://127.0.0.1:8083>. Веб-интерфейс встроен в бинарник, поэтому
собранный файл запускается из любого каталога:

```bash
CGO_ENABLED=0 go build -o rtmptowebrtc .
./rtmptowebrtc -config /etc/rtmptowebrtc.json
```

Docker:

```bash
docker build -t rtmptowebrtc .
docker run --network host -v $PWD/config.json:/app/config.json rtmptowebrtc
```

Медиа WebRTC идёт по UDP-портам, которые выбираются во время работы. В Docker
используйте `--network host` либо соберите всех зрителей на одном порту через
`webrtc_port`, опубликуйте его (`-p 8443:8443/udp -p 8443:8443/tcp`) и укажите
IP хоста в `ice_candidates`.

## Как это работает

```mermaid
flowchart LR
    pub["RTMP-сервер"] -- "RTMP" --> hub["relay.Hub<br/>одна сессия на поток"]
    hub --> gop[("кэш GOP")]
    gop --> p1["WebRTC-пир"] -- "SRTP" --> b1["браузер"]
    gop --> p2["WebRTC-пир"] -- "SRTP" --> b2["браузер"]
```

1. Страница плеера запрашивает `GET /stream/codec/{name}` и узнаёт дорожки.
   Это запускает поток по требованию и ждёт кодеки (для H.264 — пока не
   известны SPS и PPS).
2. Браузер отправляет SDP offer на `POST /stream/receiver/{name}`. Сервер
   отвечает; когда пир подключён, подписывает зрителя и копирует пакеты в
   WebRTC.
3. Зритель постоянного потока начинает с последнего ключевого кадра (поток
   хранит последний GOP), поэтому картинка появляется сразу. Поток по
   требованию начинает со следующего ключевого кадра. Отставший зритель
   теряет пакеты и продолжается с ключевого кадра: битой картинки нет, и
   других зрителей он не тормозит.
4. Когда браузер уходит, пир закрывается и зритель освобождается. Поток по
   требованию отключается от RTMP через 20 с без зрителей; постоянный поток
   переподключается всегда.

Схемы — в [doc/architecture.md](doc/architecture.md).

Три пакета:

| Пакет | Задача |
|---|---|
| `internal/config` | `config.json`: разбор, значения по умолчанию, проверка |
| vdk `av/relay` | переподключения и раздача зрителям (vdk `av/pubsub`). Штатный наборщик — RTSP, поэтому здесь передаётся свой |
| `internal/server` | страницы, сигнализация, CORS, сессия воспроизведения RTMP (vdk `format/rtmp`), пакеты → муксер vdk `webrtcv4` |

`main.go` связывает их и обрабатывает флаги и остановку.

Процесс **воспроизводит** RTMP URL. Он не принимает публикаторов. В `url`
укажите RTMP-сервер (mediamtx, nginx-rtmp, SRS), куда энкодер публикует.

## Настройка

```json
{
  "server": {
    "http_port": ":8083",
    "ice_servers": ["stun:stun.l.google.com:19302"],
    "ice_username": "",
    "ice_credential": "",
    "ice_candidates": [],
    "webrtc_port": 0,
    "webrtc_port_min": 0,
    "webrtc_port_max": 0,
    "cross_origin_domains": []
  },
  "streams": {
    "garage": {
      "url": "rtmp://127.0.0.1:1935/live/garage",
      "on_demand": true,
      "disable_audio": false,
      "max_viewers": 0,
      "debug": false
    }
  }
}
```

| Ключ | Значение |
|---|---|
| `http_port` | адрес, `:8083` или `127.0.0.1:8083` |
| `ice_servers` | URL STUN/TURN. Их использует сервер **и** страница плеера, поэтому TURN достаточно указать здесь |
| `ice_username`, `ice_credential` | учётные данные TURN |
| `ice_candidates` | публичные IP для анонса (мост Docker, облачная ВМ, NAT 1:1) |
| `webrtc_port` | один порт на всех зрителей, UDP и TCP (ICE-TCP, если UDP закрыт). Не вместе с диапазоном |
| `webrtc_port_min`, `webrtc_port_max` | диапазон UDP для медиа; оба или ни одного, min < max |
| `cross_origin_domains` | источники CORS. Пусто: любой источник, без учётных данных |
| `url` | play URL `rtmp://` или `rtmps://`. Спецсимволы в пароле кодируйте (`@` → `%40`). Без порта `rtmps` идёт на 443. Формы URL: [руководство](doc/guide.md#stream-urls) |
| `on_demand` | подключаться к RTMP, только пока кто-то смотрит |
| `disable_audio` | не поднимать аудиодорожку. У RTMP звук часто AAC, его браузер не играет; видео остаётся |
| `max_viewers` | сколько браузеров сразу, 0 — без предела; лишние получают 429 |
| `udp` | ключ принимается и игнорируется. RTMP — это TCP |
| `insecure_tls` | `rtmps://`: принять самоподписанный сертификат |
| `debug` | журнал команд RTMP. У vdk `format/rtmp` один флаг на процесс |

О неизвестных ключах сообщается при старте. Без файла сервер стартует с
флагами: `-listen :8083 -udp_min 50000 -udp_max 50100 -ice_server stun:...`.
`-config path` выбирает файл.

## HTTP API

| Запрос | Ответ |
|---|---|
| `GET /` | редирект на плеер первого потока |
| `GET /stream/player/{name}` | страница плеера; `?embed=1` — голый плеер для `<iframe>` |
| `GET /grid` | все потоки на одной странице; `?streams=a,b` выбирает часть |
| `GET /stream/codec/{name}` | `[{"Type":"video"},{"Type":"audio"}]`, по элементу на играемую дорожку |
| `POST /stream/receiver/{name}` поле `data` = SDP offer в base64 | SDP answer в base64 |
| `POST /stream` поля `url`, `sdp64` | `{"tracks":["video"],"sdp64":"..."}` для любого RTMP URL |

Коды ошибок и пример в браузере: [doc/api.md](doc/api.md).

Ошибки приходят с кодом и текстом: 404 неизвестный поток, 400 плохой offer,
415 нет играемой дорожки, 502 RTMP-сервер недоступен (с текстом дозвона).
Чтобы встроить поток, добавьте по трансиверу на дорожку из `/stream/codec`,
отправьте offer на `/stream/receiver` и установите ответ, как в
[`web/static/js/app.js`](web/static/js/app.js).

`POST /stream` подключается туда, куда скажет клиент. Не открывайте его в
недоверенную сеть.

## Ограничения

- **Кодеки.** Видео: H.264, H.265. Аудио: PCMA (G.711 A-law), PCMU (G.711
  µ-law), Opus. AAC, MP3 и MJPEG нужно перекодировать, они пропускаются;
  поток без играемой дорожки отвечает 415. Обычный RTMP — это H.264 + AAC:
  картинка есть, звука нет. Переведите звук на G.711 или Opus либо поставьте
  транскодер (mediamtx + ffmpeg).
- **H.265 зависит от браузера.** Chrome/Edge (аппаратный декодер) и Safari
  играют H.265 по WebRTC; Firefox — нет. Публикатор должен слать Enhanced
  RTMP (hvc1). Для всех браузеров берите H.264.
- **Профиль H.264.** Браузеры декодируют только 4:2:0 и лучше без B-кадров
  (`-profile:v baseline -bf 0 -pix_fmt yuv420p` в ffmpeg).
- **RTMP — это TCP.** Режима RTP поверх UDP нет. Ключ `udp` игнорируется.
  TLS — это `rtmps://`.
- **Проба кодеков.** FLV-пробер vdk не считает `onMetaData` достаточным,
  поэтому первый ответ ждёт около 20 медиатегов. Живой публикатор проходит
  это меньше чем за секунду.
- **Сеть.** WebRTC нужен UDP-путь между браузером и этим сервером. Через
  интернет, NAT или Docker нужны STUN, часто TURN, либо проброшенный
  `webrtc_port` и публичный IP в `ice_candidates`.

[doc/issues.md](doc/issues.md) перечисляет, что покрывает эта версия, и чего
не хватает в [vdk](https://github.com/deepch/vdk).

## Разработка

```bash
go test -race -short ./...   # модульные тесты
go test -race ./...          # плюс сквозные тесты WebRTC
```

Сквозные тесты запускают настоящий клиент pion против сервера, в том числе
через один `webrtc_port`, по UDP и по TCP. Наборщик RTMP проверяется
внутренним публикатором, не камерой.

## Лицензия

MIT. Авторы: [deepch](https://github.com/deepch) (стриминг),
[vdalex25](https://github.com/vdalex25) (веб).

## Локальный запуск · Go 1.26.0+

Используйте свой тестовый источник. Храните пароли вне рабочей копии. Запускайте по одному серверу. Перед совместным использованием замените пример адресом своего источника.

```sh
git clone https://github.com/deepch/RTMPtoWebRTC.git
cd RTMPtoWebRTC
go run . -config config.json
```

### Конфигурация · [config.json](config.json)

```json
{
  "server": {
    "http_port": ":8083",
    "ice_servers": [
      "stun:stun.l.google.com:19302"
    ]
  },
  "streams": {
    "H264_AAC": {
      "on_demand": false,
      "disable_audio": true,
      "url": "rtmp://127.0.0.1:1935/demo"
    }
  }
}
```

[MediaMTX](https://github.com/bluenviron/mediamtx) + FFmpeg · localhost

```sh
ffmpeg -re -f lavfi -i testsrc2=size=640x360:rate=25 -c:v libx264 -bf 0 -g 25 -f flv rtmp://127.0.0.1:1935/demo
```

Откройте страницу ниже. Если нет изображения, проверьте первый ключевой кадр, поддержку кодека и правила брандмауэра.

<http://127.0.0.1:8083/stream/player/H264_AAC> · [API](doc/api.md) `GET /stream/codec/H264_AAC`

Выберите H.264 с коротким интервалом ключевых кадров. Для WebRTC проверьте ICE, даже если HTTP работает.

### Docker Compose · Linux

Соберите образ локально. Пример Compose использует сеть хоста в Linux. Работайте в частной сети.

```sh
docker compose -f doc/compose.yaml up --build
```

В контейнере локальный адрес ведёт в сам контейнер. Для источника на хосте укажите доступный адрес в отдельной копии конфигурации.

Для сети bridge задайте эти поля в server и укажите доступный адрес хоста в ice_candidates. `webrtc_port=8443`.

```sh
docker build -t rtmptowebrtc:local .
docker run --rm -p 8083:8083 -p 8443:8443/udp -p 8443:8443/tcp -v "$PWD/config.json:/app/config.json:ro" rtmptowebrtc:local
```

### Разработка

```sh
go test -short ./...
python3 .github/check_docs.py
```

Связанные проекты · [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb) · [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC) · [vdk](https://github.com/deepch/vdk) · [MIT](LICENSE)
