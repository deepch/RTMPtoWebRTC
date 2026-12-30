**English** · [Русский](README.ru.md) · [简体中文](README.zh-CN.md) · [Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · [Deutsch](README.de.md) · [Français](README.fr.md) · [日本語](README.ja.md)

# RTMPtoWebRTC

[![Go 1.26.0](https://img.shields.io/badge/Go-1.26.0-007d9c)](go.mod) [![MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

[Guide](doc/guide.md) · [API](doc/api.md) · [Configuration](config.json) · [Compose](doc/compose.yaml) · [Downloads v1.0.0](https://github.com/deepch/RTMPtoWebRTC/releases/tag/v1.0.0) (`./rtmptowebrtc -version`)

**Media path** · RTMP → WebRTC · H.264 / H.265 · G.711 / Opus

Pull an existing RTMP playback URL and share it with browser viewers.

Watch an RTMP stream in a browser over WebRTC. One small Go binary, no ffmpeg,
no GStreamer, no transcoding: H.264/H.265 from the publisher goes to the browser as is,
with sub-second latency.

> For HLS, MSE, a REST API and more protocols see
> [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb).

<p align="center">
  <img src="doc/img/desktop-player.jpg" alt="Player in a desktop browser" width="74%">
  &nbsp;
  <img src="doc/img/mobile-player.jpg" alt="Player on a phone" width="22%">
</p>

- **Instant start.** Always-on streams keep their last GOP, so a new
  viewer gets a picture in a fraction of a second.
- **H.264 and H.265** video, **G.711 and Opus** audio, passed through
  without transcoding. The source is RTMP or RTMPS (TCP).
- **One port for the internet.** `webrtc_port` puts all media on one UDP
  and TCP port; TURN for the strictest networks.
- **Grid, embed, mobile.** All streams on one page, a bare player for
  iframes, a layout that works on phones.
- **Small.** One static binary with the UI inside, no cgo, no ffmpeg.

| Guide | Architecture | API |
|---|---|---|
| [install, network recipes, UI, embedding, troubleshooting](doc/guide.md) | [diagrams of the data flow, lifecycle and timeouts](doc/architecture.md) | [signalling endpoints with examples](doc/api.md) |

## Quick start

Requires Go 1.26 or newer (the official toolchain, not gccgo).

```bash
git clone https://github.com/deepch/RTMPtoWebRTC
cd RTMPtoWebRTC
# put your RTMP play URL into config.json
go run .
```

Open <http://127.0.0.1:8083>. The web UI is embedded into the binary, so a
built binary runs from any directory:

```bash
CGO_ENABLED=0 go build -o rtmptowebrtc .
./rtmptowebrtc -config /etc/rtmptowebrtc.json
```

Docker:

```bash
docker build -t rtmptowebrtc .
docker run --network host -v $PWD/config.json:/app/config.json rtmptowebrtc
```

WebRTC media goes over UDP ports picked at runtime, so with Docker use
`--network host`, or put every viewer on one port with `webrtc_port`, publish
it (`-p 8443:8443/udp -p 8443:8443/tcp`) and put the host's IP into
`ice_candidates`.

## How it works

```mermaid
flowchart LR
    pub["RTMP server"] -- "RTMP" --> hub["relay.Hub<br/>one session per stream"]
    hub --> gop[("GOP cache")]
    gop --> p1["WebRTC peer"] -- "SRTP" --> b1["browser"]
    gop --> p2["WebRTC peer"] -- "SRTP" --> b2["browser"]
```

1. The player page asks `GET /stream/codec/{name}` which tracks the stream
   has. This starts an on-demand stream and waits for its codecs (for H.264,
   until SPS and PPS are known).
2. The browser sends its SDP offer to `POST /stream/receiver/{name}`. The
   server answers; once the peer is connected it subscribes a viewer to the
   stream and starts copying packets into the WebRTC peer.
3. A viewer of an always-on stream starts at the newest key frame (the
   stream keeps its last GOP), so the picture shows at once; an on-demand
   stream starts at the next key frame. A viewer that falls behind
   loses packets and resumes at the next key frame, so it never shows a
   broken picture and never slows down other viewers.
4. When the browser goes away the peer is closed and the viewer released.
   An on-demand stream disconnects from the publisher when it has had no
   viewers for 20 s; an always-on stream reconnects forever.

[doc/architecture.md](doc/architecture.md) has the sequence, lifecycle and
network diagrams.

The code is three packages:

| Package | Job |
|---|---|
| `internal/config` | `config.json`: parse, defaults, validation |
| vdk `av/relay` | reconnects and fan-out to viewers (vdk `av/pubsub`). The default dialer is RTSP, so this process passes its own |
| `internal/server` | pages, signalling API, CORS, RTMP play sessions (vdk `format/rtmp`), packets → vdk `webrtcv4` muxer |

`main.go` wires them together and handles flags and shutdown.

This process **plays** an RTMP URL. It does not accept publishers. Point
`url` at an RTMP server (mediamtx, nginx-rtmp, SRS) that the encoder
publishes to.

## Configuration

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

| Key | Meaning |
|---|---|
| `http_port` | listen address, `:8083` or `127.0.0.1:8083` |
| `ice_servers` | STUN/TURN URLs. They are used by the server **and** sent to the player, so a TURN server only has to be set here |
| `ice_username`, `ice_credential` | TURN credentials |
| `ice_candidates` | public IPs to announce (Docker bridge, cloud VM, 1:1 NAT) |
| `webrtc_port` | one port for every viewer, UDP and TCP (ICE-TCP, for networks that block UDP). The one port to forward on a router or publish from Docker. Not together with the range |
| `webrtc_port_min`, `webrtc_port_max` | UDP port range for media, both or none, min < max |
| `cross_origin_domains` | origins allowed by CORS. Empty: any origin, without credentials |
| `url` | `rtmp://` or `rtmps://` play URL. Percent-encode special characters in the password (`@` → `%40`). `rtmps` defaults to port 443 when the port is omitted. Shapes: [guide](doc/guide.md#stream-urls) |
| `on_demand` | connect to the RTMP server only while somebody watches |
| `disable_audio` | do not set up the audio track. RTMP audio is often AAC, which a browser cannot play; video is still offered |
| `max_viewers` | browsers watching at once, 0 for no limit; more get 429 |
| `udp` | accepted, ignored. RTMP is TCP |
| `insecure_tls` | `rtmps://`: accept the server's self-signed certificate |
| `debug` | log the RTMP command dialogue. vdk `format/rtmp` has one process-wide flag |

Unknown keys are reported at start-up. Without a config file the server
starts with flags: `-listen :8083 -udp_min 50000 -udp_max 50100
-ice_server stun:...`. `-config path` selects the file.

## HTTP API

| Request | Answer |
|---|---|
| `GET /` | redirect to the first stream's player |
| `GET /stream/player/{name}` | player page; `?embed=1` is the bare player for an `<iframe>` |
| `GET /grid` | every stream on one page; `?streams=a,b` picks some |
| `GET /stream/codec/{name}` | `[{"Type":"video"},{"Type":"audio"}]`, one entry per playable track |
| `POST /stream/receiver/{name}` form `data` = base64 SDP offer | base64 SDP answer |
| `POST /stream` form `url`, `sdp64` | `{"tracks":["video"],"sdp64":"..."}` for any RTMP URL |

Details, error codes and a browser example: [doc/api.md](doc/api.md).

Errors come back with a status code and a message: 404 unknown stream,
400 bad offer, 415 no playable track, 502 the RTMP server is not reachable
(with the dial error). To embed a stream in your own page, add one transceiver
per track from `/stream/codec`, send the offer to `/stream/receiver` and set
the answer, as [`web/static/js/app.js`](web/static/js/app.js) does.

`POST /stream` connects to whatever URL the client sends. Do not expose it to
untrusted networks.

## Limitations

- **Codecs.** Video: H.264, H.265. Audio: PCMA (G.711 A-law), PCMU (G.711
  µ-law), Opus. AAC, MP3, MJPEG need transcoding and are skipped; a stream
  without a playable track answers 415. Most RTMP publishers send H.264 + AAC:
  the picture plays, the audio does not. Switch the publisher to G.711 or Opus,
  or put a transcoder (mediamtx + ffmpeg) in front.
- **H.265 needs browser support.** Chrome/Edge (hardware decoder) and
  Safari play H.265 over WebRTC; Firefox does not and gets audio only, or
  an error if the stream has no audio. The publisher must send Enhanced RTMP
  (hvc1). Use H.264 for every browser.
- **H.264 profile.** Browsers decode 4:2:0 only; encode without B-frames
  (`-profile:v baseline -bf 0 -pix_fmt yuv420p` in ffmpeg).
- **RTMP is TCP.** There is no RTP-over-UDP mode. `udp` in the config is
  ignored. TLS is `rtmps://`.
- **Codec probe.** vdk's FLV prober does not treat `onMetaData` as "codecs
  known", so the first answer waits until about 20 media tags have arrived.
  A live publisher passes that in under a second.
- **Network.** WebRTC needs a UDP path between the browser and the server.
  Over the internet, behind NAT or in Docker you need STUN, often TURN, or
  `webrtc_port` forwarded on the router plus the public IP in
  `ice_candidates`.

[doc/issues.md](doc/issues.md) lists what this version covers, including what
is missing in [vdk](https://github.com/deepch/vdk).

## Development

```bash
go test -race -short ./...   # unit tests
go test -race ./...          # plus the WebRTC end-to-end tests
```

The end-to-end tests run a real pion WebRTC client against the server,
also over the single `webrtc_port`, UDP and TCP. The RTMP dialer is tested
against an in-process publisher, not a camera.

## License

MIT. Authors: [deepch](https://github.com/deepch) (streaming),
[vdalex25](https://github.com/vdalex25) (web).

## Local setup · Go 1.26.0+

Use a test source you control. Keep credentials outside the checkout. Run one server at a time. Replace the example address with your own source before sharing this service.

```sh
git clone https://github.com/deepch/RTMPtoWebRTC.git
cd RTMPtoWebRTC
go run . -config config.json
```

### Local sample · [config.json](config.json)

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

Start [MediaMTX](https://github.com/bluenviron/mediamtx) on the same host, then run this synthetic publisher in a separate terminal. Stop it with Ctrl+C.

```sh
ffmpeg -re -f lavfi -i testsrc2=size=640x360:rate=25 -c:v libx264 -bf 0 -g 25 -f flv rtmp://127.0.0.1:1935/demo
```

Open the page below. Check the first keyframe, codec support and firewall rules if the player stays blank.

<http://127.0.0.1:8083/stream/player/H264_AAC> · [API](doc/api.md) `GET /stream/codec/H264_AAC`

Use H.264 with a short keyframe interval. For WebRTC, check ICE connectivity even when HTTP works.

### Docker Compose · Linux

Build the image locally. The Compose example uses host networking on Linux. Use a private network.

```sh
docker compose -f doc/compose.yaml up --build
```

In a container, loopback points to the container. For a source on the host, use a reachable address in a private copy of the configuration.

For bridge networking, set the following fields under server and advertise a reachable host address in ice_candidates. `webrtc_port=8443`.

```sh
docker build -t rtmptowebrtc:local .
docker run --rm -p 8083:8083 -p 8443:8443/udp -p 8443:8443/tcp -v "$PWD/config.json:/app/config.json:ro" rtmptowebrtc:local
```

### Verify the checkout

```sh
go test -short ./...
python3 .github/check_docs.py
```

Related projects · [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb) · [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC) · [vdk](https://github.com/deepch/vdk) · [MIT](LICENSE)
