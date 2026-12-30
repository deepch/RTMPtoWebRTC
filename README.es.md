[English](README.md) · [Русский](README.ru.md) · [简体中文](README.zh-CN.md) · **Español** · [Português (Brasil)](README.pt-BR.md) · [Deutsch](README.de.md) · [Français](README.fr.md) · [日本語](README.ja.md)

# RTMPtoWebRTC

[![Go 1.26.0](https://img.shields.io/badge/Go-1.26.0-007d9c)](go.mod) [![MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

[Guía](doc/guide.md) · [API](doc/api.md) · [Configuración](config.json) · [Compose](doc/compose.yaml) · [Descargas v1.0.0](https://github.com/deepch/RTMPtoWebRTC/releases/tag/v1.0.0) (`./rtmptowebrtc -version`)

**Flujo multimedia** · RTMP → WebRTC · H.264 / H.265 · G.711 / Opus

Usa una URL de reproducción RTMP existente para servir vídeo a varios navegadores.

Vea un flujo RTMP en el navegador por WebRTC. Un binario pequeño en Go, sin
ffmpeg, sin GStreamer y sin transcodificar: el H.264/H.265 del publicador
llega al navegador tal cual, con menos de un segundo de latencia.

> Para HLS, MSE, una API REST y más protocolos, vea
> [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb).

- **Arranque inmediato.** Los flujos siempre conectados guardan el último GOP,
  así que un espectador nuevo tiene imagen en una fracción de segundo.
- **Vídeo H.264 y H.265**, **audio G.711 y Opus**, sin transcodificar. La
  fuente es RTMP o RTMPS (TCP).
- **Un puerto hacia internet.** `webrtc_port` pone todo el medio en un solo
  puerto UDP y TCP; TURN para las redes más estrictas.
- **Rejilla, incrustar, móvil.** Todos los flujos en una página, un reproductor
  desnudo para iframes y un diseño que funciona en el teléfono.
- **Pequeño.** Un binario estático con la interfaz dentro, sin cgo ni ffmpeg.

| Guía | Arquitectura | API |
|---|---|---|
| [instalación, red, interfaz, incrustar, fallos](doc/guide.md) | [diagramas del flujo, el ciclo y los plazos](doc/architecture.md) | [señalización con ejemplos](doc/api.md) |

## Inicio rápido

Hace falta Go 1.26 o más nuevo (la cadena oficial, no gccgo).

```bash
git clone https://github.com/deepch/RTMPtoWebRTC
cd RTMPtoWebRTC
# ponga la URL de reproducción RTMP en config.json
go run .
```

Abra <http://127.0.0.1:8083>. La interfaz va dentro del binario, así que el
ejecutable funciona desde cualquier directorio:

```bash
CGO_ENABLED=0 go build -o rtmptowebrtc .
./rtmptowebrtc -config /etc/rtmptowebrtc.json
```

Docker:

```bash
docker build -t rtmptowebrtc .
docker run --network host -v $PWD/config.json:/app/config.json rtmptowebrtc
```

El medio WebRTC sale por puertos UDP elegidos al vuelo. Con Docker use
`--network host`, o junte a todos los espectadores en un puerto con
`webrtc_port`, publíquelo (`-p 8443:8443/udp -p 8443:8443/tcp`) y ponga la IP
del host en `ice_candidates`.

## Cómo funciona

```mermaid
flowchart LR
    pub["servidor RTMP"] -- "RTMP" --> hub["relay.Hub<br/>una sesión por flujo"]
    hub --> gop[("caché GOP")]
    gop --> p1["par WebRTC"] -- "SRTP" --> b1["navegador"]
    gop --> p2["par WebRTC"] -- "SRTP" --> b2["navegador"]
```

1. La página pide `GET /stream/codec/{name}` para saber las pistas. Eso
   arranca un flujo bajo demanda y espera los códecs (en H.264, hasta conocer
   SPS y PPS).
2. El navegador envía su oferta SDP a `POST /stream/receiver/{name}`. El
   servidor responde; cuando el par está conectado, suscribe un espectador y
   copia paquetes hacia WebRTC.
3. Un espectador de un flujo siempre activo empieza en el último fotograma
   clave. Uno bajo demanda espera el siguiente. Quien se atrasa pierde
   paquetes y sigue en el próximo fotograma clave: no muestra una imagen rota
   ni frena a los demás.
4. Si el navegador se va, el par se cierra y el espectador se libera. Un flujo
   bajo demanda se desconecta del RTMP a los 20 s sin espectadores; uno siempre
   activo reconecta sin parar.

Los diagramas están en [doc/architecture.md](doc/architecture.md).

Tres paquetes:

| Paquete | Tarea |
|---|---|
| `internal/config` | `config.json`: lectura, valores por defecto, validación |
| vdk `av/relay` | reconexión y reparto a espectadores (vdk `av/pubsub`). El marcador por defecto es RTSP, así que este proceso pasa el suyo |
| `internal/server` | páginas, señalización, CORS, sesión de reproducción RTMP (vdk `format/rtmp`), paquetes → muxer vdk `webrtcv4` |

`main.go` los une y atiende las banderas y el apagado.

Este proceso **reproduce** una URL RTMP. No acepta publicadores. `url` apunta
a un servidor RTMP (mediamtx, nginx-rtmp, SRS) al que el codificador publica.

## Configuración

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

| Clave | Significado |
|---|---|
| `http_port` | dirección, `:8083` o `127.0.0.1:8083` |
| `ice_servers` | URLs STUN/TURN. Las usa el servidor **y** el reproductor |
| `ice_username`, `ice_credential` | credenciales TURN |
| `ice_candidates` | IPs públicas a anunciar (puente Docker, VM, NAT 1:1) |
| `webrtc_port` | un puerto para todos, UDP y TCP (ICE-TCP). No junto con el rango |
| `webrtc_port_min`, `webrtc_port_max` | rango UDP del medio; los dos o ninguno, min < max |
| `cross_origin_domains` | orígenes CORS. Vacío: cualquiera, sin credenciales |
| `url` | URL de reproducción `rtmp://` o `rtmps://`. Codifique el `@` de la clave como `%40`. Sin puerto, `rtmps` usa 443. Formas: [guía](doc/guide.md#stream-urls) |
| `on_demand` | conectar al RTMP solo mientras alguien mira |
| `disable_audio` | no ofrecer audio. El RTMP suele llevar AAC, que el navegador no reproduce; el vídeo sigue |
| `max_viewers` | navegadores a la vez; 0 es sin límite; el resto recibe 429 |
| `udp` | se acepta y se ignora. RTMP es TCP |
| `insecure_tls` | `rtmps://`: aceptar un certificado autofirmado |
| `debug` | registrar el diálogo RTMP. En vdk `format/rtmp` el indicador es de todo el proceso |

Las claves desconocidas se avisan al arrancar. Sin archivo, el servidor usa
banderas: `-listen :8083 -udp_min 50000 -udp_max 50100 -ice_server stun:...`.
`-config ruta` elige el archivo.

## API HTTP

| Petición | Respuesta |
|---|---|
| `GET /` | redirección al reproductor del primer flujo |
| `GET /stream/player/{name}` | página; `?embed=1` es el reproductor pelado para un `<iframe>` |
| `GET /grid` | todos los flujos; `?streams=a,b` elige algunos |
| `GET /stream/codec/{name}` | `[{"Type":"video"},{"Type":"audio"}]`, una entrada por pista reproducible |
| `POST /stream/receiver/{name}` campo `data` = oferta SDP en base64 | respuesta SDP en base64 |
| `POST /stream` campos `url`, `sdp64` | `{"tracks":["video"],"sdp64":"..."}` para cualquier URL RTMP |

Códigos y un ejemplo de navegador: [doc/api.md](doc/api.md).

Los errores traen código y texto: 404 flujo desconocido, 400 oferta mala,
415 ninguna pista reproducible, 502 el servidor RTMP no responde. Para
incrustar un flujo, añada un transceptor por pista de `/stream/codec`, envíe
la oferta a `/stream/receiver` y aplique la respuesta, como en
[`web/static/js/app.js`](web/static/js/app.js).

`POST /stream` se conecta a la URL que envíe el cliente. No lo exponga a una
red que no controle.

## Límites

- **Códecs.** Vídeo: H.264, H.265. Audio: PCMA, PCMU, Opus. AAC, MP3 y MJPEG
  hay que transcodificarlos y se omiten; un flujo sin pista reproducible
  responde 415. Lo habitual en RTMP es H.264 + AAC: hay imagen y no hay audio.
  Pase el audio a G.711 u Opus, o ponga un transcodificador delante.
- **H.265 depende del navegador.** Chrome/Edge y Safari lo reproducen; Firefox
  no. El publicador debe enviar Enhanced RTMP (hvc1). Use H.264 para todos.
- **Perfil H.264.** Los navegadores decodifican 4:2:0 y van mejor sin cuadros B
  (`-profile:v baseline -bf 0 -pix_fmt yuv420p`).
- **RTMP es TCP.** No hay RTP sobre UDP. `udp` se ignora. TLS es `rtmps://`.
- **Sondeo de códecs.** El probador FLV de vdk no toma `onMetaData` como
  suficiente, así que la primera respuesta espera unos 20 tags. Un publicador
  en vivo lo cruza en menos de un segundo.
- **Red.** WebRTC necesita un camino UDP entre el navegador y este servidor.
  En internet, tras NAT o en Docker, haga falta STUN, a menudo TURN, o
  `webrtc_port` reenviado y la IP pública en `ice_candidates`.

[doc/issues.md](doc/issues.md) dice qué cubre esta versión y qué falta en
[vdk](https://github.com/deepch/vdk).

## Desarrollo

```bash
go test -race -short ./...   # pruebas unitarias
go test -race ./...          # más las pruebas WebRTC de extremo a extremo
```

Esas pruebas levantan un cliente pion real, también por el único
`webrtc_port`, en UDP y en TCP. El marcador RTMP se prueba contra un
publicador en el mismo proceso, no contra una cámara.

## Licencia

MIT. Autores: [deepch](https://github.com/deepch) (vídeo),
[vdalex25](https://github.com/vdalex25) (web).

## Inicio local · Go 1.26.0+

Usa una fuente de prueba propia. Guarda las credenciales fuera del repositorio. Ejecuta un solo servidor a la vez. Cambia la dirección del ejemplo por tu fuente antes de compartir el servicio.

```sh
git clone https://github.com/deepch/RTMPtoWebRTC.git
cd RTMPtoWebRTC
go run . -config config.json
```

### Configuración · [config.json](config.json)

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

Abre la página indicada. Si no hay imagen, comprueba el primer fotograma clave, el códec y el cortafuegos.

<http://127.0.0.1:8083/stream/player/H264_AAC> · [API](doc/api.md) `GET /stream/codec/H264_AAC`

Usa H.264 con fotogramas clave frecuentes. Con WebRTC comprueba ICE aunque HTTP funcione.

### Docker Compose · Linux

Construye la imagen localmente. El ejemplo de Compose usa la red del anfitrión en Linux. Usa una red privada.

```sh
docker compose -f doc/compose.yaml up --build
```

La dirección de bucle local dentro del contenedor apunta al propio contenedor. Para una fuente del anfitrión, indica una dirección accesible en una copia privada de la configuración.

En la red bridge, añade estos campos a server e indica una dirección accesible del anfitrión en ice_candidates. `webrtc_port=8443`.

```sh
docker build -t rtmptowebrtc:local .
docker run --rm -p 8083:8083 -p 8443:8443/udp -p 8443:8443/tcp -v "$PWD/config.json:/app/config.json:ro" rtmptowebrtc:local
```

### Desarrollo

```sh
go test -short ./...
python3 .github/check_docs.py
```

Proyectos relacionados · [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb) · [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC) · [vdk](https://github.com/deepch/vdk) · [MIT](LICENSE)
