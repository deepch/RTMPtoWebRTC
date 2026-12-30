[English](README.md) · [Русский](README.ru.md) · [简体中文](README.zh-CN.md) · [Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · **Deutsch** · [Français](README.fr.md) · [日本語](README.ja.md)

# RTMPtoWebRTC

[![Go 1.26.0](https://img.shields.io/badge/Go-1.26.0-007d9c)](go.mod) [![MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

[Anleitung](doc/guide.md) · [API](doc/api.md) · [Konfiguration](config.json) · [Compose](doc/compose.yaml) · [Downloads v1.0.0](https://github.com/deepch/RTMPtoWebRTC/releases/tag/v1.0.0) (`./rtmptowebrtc -version`)

**Medienfluss** · RTMP → WebRTC · H.264 / H.265 · G.711 / Opus

Verteilen Sie eine vorhandene RTMP-Wiedergabequelle an mehrere Browser.

Einen RTMP-Strom im Browser über WebRTC ansehen. Eine kleine Go-Datei, ohne
ffmpeg, ohne GStreamer, ohne Umkodieren: H.264/H.265 vom Publisher kommt
unverändert im Browser an, mit unter einer Sekunde Verzögerung.

> Für HLS, MSE, eine REST-API und weitere Protokolle siehe
> [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb).

- **Sofortbild.** Dauerhaft verbundene Ströme behalten die letzte GOP, ein
  neuer Zuschauer hat das Bild in einem Bruchteil einer Sekunde.
- **H.264- und H.265-Video**, **G.711- und Opus-Audio**, ohne Umkodieren.
  Die Quelle ist RTMP oder RTMPS (TCP).
- **Ein Port ins Netz.** `webrtc_port` legt alle Medien auf einen UDP- und
  TCP-Port; TURN für die strengsten Netze.
- **Raster, Einbetten, Telefon.** Alle Ströme auf einer Seite, ein nackter
  Player für iframes, ein Layout, das auf dem Telefon funktioniert.
- **Klein.** Eine statische Datei mit eingebauter Oberfläche, kein cgo, kein ffmpeg.

| Anleitung | Architektur | API |
|---|---|---|
| [Installation, Netz, Oberfläche, Einbetten, Fehler](doc/guide.md) | [Diagramme zu Datenfluss, Lebenszyklus und Zeitlimits](doc/architecture.md) | [Signalisierung mit Beispielen](doc/api.md) |

## Schnellstart

Go 1.26 oder neuer (die offizielle Werkzeugkette, nicht gccgo).

```bash
git clone https://github.com/deepch/RTMPtoWebRTC
cd RTMPtoWebRTC
# RTMP-Wiedergabe-URL in config.json eintragen
go run .
```

Öffnen Sie <http://127.0.0.1:8083>. Die Oberfläche steckt in der Datei, die
gebaute Datei läuft aus jedem Verzeichnis:

```bash
CGO_ENABLED=0 go build -o rtmptowebrtc .
./rtmptowebrtc -config /etc/rtmptowebrtc.json
```

Docker:

```bash
docker build -t rtmptowebrtc .
docker run --network host -v $PWD/config.json:/app/config.json rtmptowebrtc
```

WebRTC-Medien laufen über UDP-Ports, die zur Laufzeit gewählt werden. Mit
Docker `--network host` verwenden, oder alle Zuschauer mit `webrtc_port` auf
einen Port legen, den Port veröffentlichen
(`-p 8443:8443/udp -p 8443:8443/tcp`) und die Host-IP in `ice_candidates`
schreiben.

## Ablauf

```mermaid
flowchart LR
    pub["RTMP-Server"] -- "RTMP" --> hub["relay.Hub<br/>eine Sitzung pro Strom"]
    hub --> gop[("GOP-Cache")]
    gop --> p1["WebRTC-Peer"] -- "SRTP" --> b1["Browser"]
    gop --> p2["WebRTC-Peer"] -- "SRTP" --> b2["Browser"]
```

1. Die Seite fragt `GET /stream/codec/{name}` nach den Spuren. Das startet
   einen Strom auf Abruf und wartet auf die Codecs (bei H.264, bis SPS und PPS
   bekannt sind).
2. Der Browser schickt sein SDP-Offer an `POST /stream/receiver/{name}`. Der
   Server antwortet; sobald der Peer steht, abonniert er einen Zuschauer und
   kopiert Pakete ins WebRTC.
3. Ein Zuschauer eines dauerhaften Stroms beginnt am letzten Schlüsselbild.
   Auf Abruf am nächsten. Wer zurückfällt, verliert Pakete und setzt am
   nächsten Schlüsselbild fort: kein zerstörtes Bild, und die anderen warten
   nicht.
4. Geht der Browser weg, schließt der Peer und der Zuschauer wird frei. Ein
   Strom auf Abruf trennt sich nach 20 s ohne Zuschauer vom RTMP; ein
   dauerhafter verbindet sich immer wieder.

Die Diagramme stehen in [doc/architecture.md](doc/architecture.md).

Drei Pakete:

| Paket | Aufgabe |
|---|---|
| `internal/config` | `config.json`: lesen, Vorgaben, prüfen |
| vdk `av/relay` | Wiederverbinden und Verteilen (vdk `av/pubsub`). Der eingebaute Wähler spricht RTSP, deshalb übergibt dieser Prozess seinen eigenen |
| `internal/server` | Seiten, Signalisierung, CORS, RTMP-Wiedergabe (vdk `format/rtmp`), Pakete → vdk-`webrtcv4`-Muxer |

`main.go` verbindet sie und behandelt Flags und das Beenden.

Dieser Prozess **spielt** eine RTMP-URL ab. Er nimmt keine Publisher an.
`url` zeigt auf einen RTMP-Server (mediamtx, nginx-rtmp, SRS), zu dem der
Encoder sendet.

## Konfiguration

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

| Schlüssel | Bedeutung |
|---|---|
| `http_port` | Adresse, `:8083` oder `127.0.0.1:8083` |
| `ice_servers` | STUN/TURN-URLs. Server **und** Player verwenden sie |
| `ice_username`, `ice_credential` | TURN-Zugangsdaten |
| `ice_candidates` | öffentliche IPs (Docker-Bridge, Cloud-VM, 1:1-NAT) |
| `webrtc_port` | ein Port für alle, UDP und TCP (ICE-TCP). Nicht zusammen mit dem Bereich |
| `webrtc_port_min`, `webrtc_port_max` | UDP-Bereich für Medien; beide oder keiner, min < max |
| `cross_origin_domains` | CORS-Origins. Leer: jeder, ohne Zugangsdaten |
| `url` | Wiedergabe-URL `rtmp://` oder `rtmps://`. `@` im Passwort als `%40`. Ohne Port nutzt `rtmps` 443. Formen: [Anleitung](doc/guide.md#stream-urls) |
| `on_demand` | nur verbinden, solange jemand zuschaut |
| `disable_audio` | keine Audiospur. RTMP trägt oft AAC, das der Browser nicht spielt; das Bild bleibt |
| `max_viewers` | Browser gleichzeitig; 0 heißt ohne Grenze; weitere bekommen 429 |
| `udp` | wird gelesen und ignoriert. RTMP ist TCP |
| `insecure_tls` | `rtmps://`: selbstsigniertes Zertifikat annehmen |
| `debug` | RTMP-Befehle protokollieren. Bei vdk `format/rtmp` gilt das Flag für den ganzen Prozess |

Unbekannte Schlüssel werden beim Start gemeldet. Ohne Datei startet der Server
mit Flags: `-listen :8083 -udp_min 50000 -udp_max 50100 -ice_server stun:...`.
`-config pfad` wählt die Datei.

## HTTP-API

| Anfrage | Antwort |
|---|---|
| `GET /` | Weiterleitung zum Player des ersten Stroms |
| `GET /stream/player/{name}` | Seite; `?embed=1` ist der nackte Player für ein `<iframe>` |
| `GET /grid` | alle Ströme; `?streams=a,b` wählt einige |
| `GET /stream/codec/{name}` | `[{"Type":"video"},{"Type":"audio"}]`, ein Eintrag je spielbarer Spur |
| `POST /stream/receiver/{name}` Feld `data` = SDP-Offer, base64 | SDP-Answer, base64 |
| `POST /stream` Felder `url`, `sdp64` | `{"tracks":["video"],"sdp64":"..."}` für jede RTMP-URL |

Fehlercodes und ein Browser-Beispiel: [doc/api.md](doc/api.md).

Fehler kommen mit Status und Text: 404 unbekannter Strom, 400 schlechtes
Offer, 415 keine spielbare Spur, 502 der RTMP-Server ist nicht erreichbar.
Zum Einbetten je Spur aus `/stream/codec` einen Transceiver, das Offer an
`/stream/receiver`, die Antwort setzen, wie in
[`web/static/js/app.js`](web/static/js/app.js).

`POST /stream` verbindet sich mit der URL, die der Client schickt. Nicht in
ein Netz stellen, dem Sie nicht trauen.

## Grenzen

- **Codecs.** Video: H.264, H.265. Audio: PCMA, PCMU, Opus. AAC, MP3 und MJPEG
  brauchen Umkodieren und werden übersprungen; ein Strom ohne spielbare Spur
  antwortet 415. Übliches RTMP ist H.264 + AAC: Bild ja, Ton nein. Audio auf
  G.711 oder Opus stellen oder einen Transcoder davorsetzen.
- **H.265 hängt am Browser.** Chrome/Edge und Safari spielen es, Firefox nicht.
  Der Publisher muss Enhanced RTMP (hvc1) senden. Für alle Browser H.264.
- **H.264-Profil.** Browser dekodieren nur 4:2:0 und mögen keine B-Frames
  (`-profile:v baseline -bf 0 -pix_fmt yuv420p`).
- **RTMP ist TCP.** Kein RTP über UDP. `udp` wird ignoriert. TLS ist `rtmps://`.
- **Codec-Suche.** Der FLV-Prober von vdk nimmt `onMetaData` nicht als
  ausreichend, die erste Antwort wartet auf etwa 20 Tags. Ein laufender
  Publisher schafft das in unter einer Sekunde.
- **Netz.** WebRTC braucht einen UDP-Weg zwischen Browser und diesem Server.
  Im Internet, hinter NAT oder in Docker: STUN, oft TURN, oder weitergeleiteter
  `webrtc_port` und die öffentliche IP in `ice_candidates`.

[doc/issues.md](doc/issues.md) sagt, was diese Fassung abdeckt und was in
[vdk](https://github.com/deepch/vdk) fehlt.

## Entwicklung

```bash
go test -race -short ./...   # Modultests
go test -race ./...          # dazu die WebRTC-End-zu-End-Tests
```

Die End-zu-End-Tests starten einen echten pion-Client, auch über den einen
`webrtc_port`, per UDP und TCP. Der RTMP-Wähler wird gegen einen Publisher im
selben Prozess geprüft, nicht gegen eine Kamera.

## Lizenz

MIT. Autoren: [deepch](https://github.com/deepch) (Streaming),
[vdalex25](https://github.com/vdalex25) (Web).

## Lokaler Start · Go 1.26.0+

Verwenden Sie eine eigene Testquelle. Speichern Sie Zugangsdaten außerhalb des Repositorys. Starten Sie jeweils nur einen Server. Ersetzen Sie die Beispieladresse vor der Freigabe durch Ihre eigene Quelle.

```sh
git clone https://github.com/deepch/RTMPtoWebRTC.git
cd RTMPtoWebRTC
go run . -config config.json
```

### Konfiguration · [config.json](config.json)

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

Öffnen Sie die unten angegebene Seite. Prüfen Sie bei fehlendem Bild das erste Schlüsselbild, die Codec-Unterstützung und die Firewall.

<http://127.0.0.1:8083/stream/player/H264_AAC> · [API](doc/api.md) `GET /stream/codec/H264_AAC`

Verwenden Sie H.264 mit kurzen Schlüsselbildabständen. Prüfen Sie bei WebRTC auch dann ICE, wenn HTTP funktioniert.

### Docker Compose · Linux

Bauen Sie das Image lokal. Das Compose-Beispiel nutzt unter Linux das Hostnetzwerk. Verwenden Sie ein privates Netz.

```sh
docker compose -f doc/compose.yaml up --build
```

Im Container verweist die Loopback-Adresse auf den Container selbst. Für eine Quelle auf dem Host tragen Sie eine erreichbare Adresse in eine private Konfigurationskopie ein.

Setzen Sie im Bridge-Modus diese Felder unter server und tragen Sie eine erreichbare Hostadresse in ice_candidates ein. `webrtc_port=8443`.

```sh
docker build -t rtmptowebrtc:local .
docker run --rm -p 8083:8083 -p 8443:8443/udp -p 8443:8443/tcp -v "$PWD/config.json:/app/config.json:ro" rtmptowebrtc:local
```

### Entwicklung

```sh
go test -short ./...
python3 .github/check_docs.py
```

Verwandte Projekte · [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb) · [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC) · [vdk](https://github.com/deepch/vdk) · [MIT](LICENSE)
