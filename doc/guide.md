# User guide

Everything needed to run RTMPtoWebRTC: install, configure for your
network, use the web UI, embed a stream in your own page and fix common
problems. How it works inside is in [architecture.md](architecture.md),
the HTTP endpoints in [api.md](api.md).

- [Install](#install)
- [First run without a camera](#first-run-without-a-camera)
- [Stream URLs](#stream-urls)
- [Configuration recipes](#configuration-recipes)
- [The web UI](#the-web-ui)
- [Embedding a stream](#embedding-a-stream)
- [Running in production](#running-in-production)
- [Troubleshooting](#troubleshooting)

## Install

### From source

Go 1.26 or newer, the official toolchain (gccgo does not work).

```bash
git clone https://github.com/deepch/RTMPtoWebRTC
cd RTMPtoWebRTC
go run .                      # uses ./config.json
```

The web UI is embedded, so the built binary runs from any directory and
needs nothing next to it:

```bash
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o rtmptowebrtc .
./rtmptowebrtc -config /etc/rtmptowebrtc/config.json
```

Cross-compile for a Raspberry Pi, a NAS or Windows the usual Go way:

```bash
GOOS=linux   GOARCH=arm64 CGO_ENABLED=0 go build -o rtmptowebrtc-arm64 .
GOOS=linux   GOARCH=arm   GOARM=7 CGO_ENABLED=0 go build -o rtmptowebrtc-armv7 .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o rtmptowebrtc.exe .
```

On Windows `build.cmd` builds both `windows/386` and `windows/amd64`.

### Docker

```bash
docker build -t rtmptowebrtc .
docker run -d --name rtmptowebrtc --network host \
  -v $PWD/config.json:/app/config.json rtmptowebrtc
```

`--network host` is the simplest choice: WebRTC picks UDP ports at
runtime. With a bridge network, put all peers on one port instead:

```json
{ "server": { "http_port": ":8083", "webrtc_port": 8443, "ice_candidates": ["192.168.1.20"] } }
```

```bash
docker run -d --name rtmptowebrtc \
  -p 8083:8083 -p 8443:8443/udp -p 8443:8443/tcp \
  -v $PWD/config.json:/app/config.json rtmptowebrtc
```

`ice_candidates` is the address browsers can reach: the Docker host's LAN
IP, or the public IP when watching from the internet.

Docker Compose:

```yaml
services:
  rtmptowebrtc:
    build: .
    restart: unless-stopped
    ports:
      - "8083:8083"
      - "8443:8443/udp"
      - "8443:8443/tcp"
    volumes:
      - ./config.json:/app/config.json:ro
```

### Without a config file

When `config.json` does not exist (and `-config` is not given), the server
starts from flags with no configured streams; any RTMP URL can still be
played from the URL bar.

```bash
./rtmptowebrtc -listen :8083 -udp_min 50000 -udp_max 50100 -ice_server stun:stun.l.google.com:19302
```

## First run without a camera

This process plays an RTMP URL. It does not listen for publishers. A local
RTMP server plus ffmpeg make a test picture in two commands. Nothing here
is a camera.

[mediamtx](https://github.com/bluenviron/mediamtx) accepts the publish and
the play on the same path:

```bash
./mediamtx &
ffmpeg -re -f lavfi -i testsrc2=size=1280x720:rate=25 \
  -c:v libx264 -profile:v baseline -bf 0 -g 50 -pix_fmt yuv420p \
  -f flv rtmp://127.0.0.1:1935/test
```

```json
{
  "server": { "http_port": "127.0.0.1:8083" },
  "streams": { "test": { "url": "rtmp://127.0.0.1:1935/test", "disable_audio": true } }
}
```

Open <http://127.0.0.1:8083>.

## Stream URLs

`url` is a **play** URL. OBS, ffmpeg and most cameras publish *to* an RTMP
server; put that server's play URL here.

Credentials go into the URL. Percent-encode special characters in the
password: `@` → `%40`, `:` → `%3A`, `#` → `%23`, `/` → `%2F`.

| Server | Play URL |
|---|---|
| mediamtx | `rtmp://host:1935/stream` |
| nginx-rtmp, application `live` | `rtmp://host:1935/live/stream` |
| SRS | `rtmp://host:1935/live/stream` |

`rtmps://` works too. With no port, vdk uses 443. The certificate is
verified, so the server needs one issued for its host name; with the
self-signed certificate many servers ship, set `insecure_tls` to true, or
use `rtmp://` on a trusted network.

Prefer a smaller encode for grids and phones: it starts faster and decodes
on any device. AAC audio is the usual RTMP default and is not playable in
the browser; `disable_audio: true` drops it and keeps the video.

## Configuration recipes

The full key reference is in the [README](../README.md#configuration).

### Home LAN

```json
{
  "server": { "http_port": ":8083" },
  "streams": {
    "front-door": { "url": "rtmp://192.168.1.64:1935/live/front", "disable_audio": true },
    "garage":     { "url": "rtmp://192.168.1.65:1935/live/garage", "on_demand": true, "disable_audio": true }
  }
}
```

`front-door` stays connected and opens instantly. `garage` connects only
while someone watches.

### Watching from the internet

1. Forward TCP 8083 (the page) and UDP+TCP 8443 (media) on the router to
   the server. Better: put the page behind a reverse proxy with TLS and a
   password, see [below](#behind-a-reverse-proxy).
2. Configure the one media port and the public address:

```json
{
  "server": {
    "http_port": ":8083",
    "webrtc_port": 8443,
    "ice_candidates": ["203.0.113.7"]
  }
}
```

With a dynamic public IP, use a TURN server instead, or update
`ice_candidates` when it changes.

### Mobile networks and strict firewalls

Some carriers and offices allow neither inbound UDP nor arbitrary TCP.
Run a TURN server ([coturn](https://github.com/coturn/coturn)) reachable
on 443 and add it:

```json
{
  "server": {
    "ice_servers": ["stun:turn.example.com:3478", "turn:turn.example.com:443?transport=tcp"],
    "ice_username": "camera",
    "ice_credential": "long-random-password"
  }
}
```

The same servers are sent to the player, so the TURN server only has to
be configured here.

### Many viewers on a weak uplink

Each viewer receives its own copy of the stream. Limit the busiest ones
and point them at a smaller encode:

```json
{
  "streams": {
    "lobby": {
      "url": "rtmp://10.0.0.12:1935/live/lobby_sub",
      "max_viewers": 5,
      "disable_audio": true
    }
  }
}
```

The sixth browser gets `429` and the player says *Too many viewers*.

### Publishers without useful audio

```json
{ "streams": { "yard": { "url": "rtmp://192.168.1.20:1935/live/yard", "disable_audio": true } } }
```

The audio track is not offered. That is the right setting when the
publisher sends AAC and the picture is what you want.

## The web UI

<p align="center">
  <img src="img/desktop-player.jpg" alt="Player with the stream list" width="100%">
</p>

**Player** (`/stream/player/{name}`, and `/` redirects to the first
stream). The list is on the left (a scrolling row on phones). The
badge shows `CONNECTING`, `LIVE` or `OFFLINE`; under the picture are the
resolution, the tracks, the bitrate and the ICE state. Hovering the
picture shows three buttons: save a snapshot (PNG, taken in the browser),
picture-in-picture and fullscreen. *Connection log* lists every step of
the connection, useful when something fails.

The URL bar plays any RTMP URL without adding it to the config (press
`/` to focus it). Such streams are on-demand and forgotten when closed.

<p align="center">
  <img src="img/desktop-grid.jpg" alt="All streams on one page" width="100%">
</p>

**Grid** (`/grid`, the *All cameras* link). Every stream at once, two per
row on laptops, three on large screens. `/grid?streams=front-door,garage`
shows only those. Each tile is an independent player; *Open* goes to the
full player.

<p align="center">
  <img src="img/mobile-player.jpg" alt="Player on a phone" width="32%">
  &nbsp;
  <img src="img/mobile-grid.jpg" alt="Grid on a phone" width="32%">
</p>

**Phones.** The layout collapses to one column. The player buttons are
always visible (there is no hover), and the video plays inline, muted, so
mobile browsers allow autoplay.

<p align="center">
  <img src="img/desktop-error.jpg" alt="The player showing a stream error" width="100%">
</p>

**Errors** are shown in the player with the server's message (the RTMP
server refused the connection, the offer was bad, the viewer limit is
full). The player retries every 3 seconds; *Retry now* skips the wait.

## Embedding a stream

### An iframe

The bare player, without header, list and log:

```html
<iframe src="http://192.168.1.20:8083/stream/player/front-door?embed=1"
        style="width: 640px; aspect-ratio: 16 / 9; border: 0"
        allow="autoplay; fullscreen; picture-in-picture"></iframe>
```

### Your own player

A minimal page that plays a configured stream with the [HTTP API](api.md).
Serve it from another origin by listing that origin in `cross_origin_domains`.

```html
<video id="v" autoplay muted playsinline controls></video>
<script>
const server = 'http://192.168.1.20:8083';
const name = 'front-door';

async function play() {
  // 1. Which tracks does the stream have?
  const tracks = await (await fetch(`${server}/stream/codec/${name}`)).json();

  // 2. Receive-only peer with one transceiver per track.
  const pc = new RTCPeerConnection();
  for (const t of tracks) pc.addTransceiver(t.Type, { direction: 'recvonly' });
  pc.ontrack = (e) => {
    const v = document.getElementById('v');
    v.srcObject ??= new MediaStream();
    v.srcObject.addTrack(e.track);
  };

  // 3. Offer, wait for ICE gathering, send it base64-encoded.
  await pc.setLocalDescription(await pc.createOffer());
  await new Promise((ok) => {
    if (pc.iceGatheringState === 'complete') return ok();
    pc.onicegatheringstatechange = () => pc.iceGatheringState === 'complete' && ok();
    setTimeout(ok, 2000);
  });
  const res = await fetch(`${server}/stream/receiver/${name}`, {
    method: 'POST',
    body: new URLSearchParams({ data: btoa(pc.localDescription.sdp) }),
  });
  if (!res.ok) throw new Error(`${res.status}: ${await res.text()}`);

  // 4. Apply the answer; media starts flowing.
  await pc.setRemoteDescription({ type: 'answer', sdp: atob(await res.text()) });
}
play().catch(console.error);
</script>
```

[`web/static/js/app.js`](../web/static/js/app.js) is the full version with
retries, statistics and error display.

## Running in production

### systemd

```ini
# /etc/systemd/system/rtmptowebrtc.service
[Unit]
Description=RTMPtoWebRTC
After=network-online.target
Wants=network-online.target

[Service]
ExecStart=/usr/local/bin/rtmptowebrtc -config /etc/rtmptowebrtc/config.json
Restart=always
RestartSec=2
DynamicUser=yes
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now rtmptowebrtc
journalctl -u rtmptowebrtc -f
```

The server shuts down cleanly on `SIGINT`/`SIGTERM`: it stops accepting
requests, closes the peers and the RTMP sessions within 5 seconds.

### Behind a reverse proxy

RTMPtoWebRTC has no user accounts. To publish it, put it behind a proxy
that adds TLS and authentication, and keep `http_port` on localhost. Only
signalling goes through the proxy; media still uses `webrtc_port`.

```nginx
server {
    listen 443 ssl;
    server_name cams.example.com;
    ssl_certificate     /etc/letsencrypt/live/cams.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/cams.example.com/privkey.pem;

    auth_basic           "Cameras";
    auth_basic_user_file /etc/nginx/cams.htpasswd;

    location / {
        proxy_pass http://127.0.0.1:8083;
        proxy_set_header Host $host;
    }
}
```

Caddy does the same in three lines:

```
cams.example.com {
    basicauth { admin <bcrypt-hash> }
    reverse_proxy 127.0.0.1:8083
}
```

`POST /stream` connects to any URL a client sends. Behind a proxy with
authentication that is fine; never expose it on an untrusted network
without one.

## Troubleshooting

Open *Connection log* under the player first: it shows which step
failed. Start the server with `"debug": true` on a stream to log the RTMP
commands. That flag is process-wide (vdk `format/rtmp` has one `Debug`
variable).

| Symptom | Cause | Fix |
|---|---|---|
| `502` *stream codecs are not ready: rtmp … connection refused* | wrong IP or port, RTMP server down, nothing published on that path | check the play URL with `ffprobe rtmp://...` from this machine |
| `502` … `setup timed out` | the path accepts the TCP connection but no media arrives | publish to that path, or fix the app/stream name |
| `415` *no track a browser can play* | publisher sends AAC/MJPEG only, or H.265 to a browser without it | H.264 video; `disable_audio` if the audio is AAC |
| `429` *Too many viewers* | `max_viewers` reached | raise the limit or use a smaller encode |
| ICE state stays `checking`, then `failed` | no network path for media | LAN: firewall on the server; internet: `webrtc_port` + `ice_candidates`, or TURN |
| works on the LAN, not over the internet or ngrok | media does not go through HTTP tunnels | see [Watching from the internet](#watching-from-the-internet) |
| black picture, audio fine | browser cannot decode the profile (4:4:4, 10-bit) | H.264 Main/High 4:2:0; ffmpeg: `-pix_fmt yuv420p` |
| stutter, frames out of order | B-frames | disable B-frames on the encoder; ffmpeg: `-bf 0` |
| long wait before the first picture | on-demand stream, long GOP, or the FLV probe (about 20 tags) | `on_demand: false`, or an I-frame interval of 1–2 s |
| H.265 plays in Chrome, not in Firefox | Firefox has no H.265 over WebRTC | use H.264, or Chrome/Edge/Safari |
| `udp: true` changes nothing | RTMP has no UDP transport | leave it false; the key is accepted so the file shape matches |

Still stuck? Open an issue with the *Connection log*, the server log and
the publisher (OBS, ffmpeg, mediamtx). See [issues.md](issues.md) for what
this version already covers.

## Binary version

Download the archive for your platform from [v1.0.0](https://github.com/deepch/RTMPtoWebRTC/releases/tag/v1.0.0), extract it and run `./rtmptowebrtc -version` in the extracted directory. This guide follows the default branch.
