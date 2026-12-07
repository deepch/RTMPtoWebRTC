# What this version covers

RTMPtoWebRTC is the RTMP player on the RTSPtoWebRTC skeleton: same config
shape, same HTTP routes, same WebRTC muxer (`format/webrtcv4`), same hub
(`av/relay`). The groups below match that note. Behavior that needed a
change in vdk is listed as missing there; this repo does not patch vdk.

`av/relay` dials RTSP only. The RTMP session is `internal/server.Dial`,
which uses `format/rtmp` and implements `relay.Source` (codecs, packet
channel, stop signal). The hub, the GOP cache and the viewer fan-out are
unchanged.

## Fixed in this tree

| Problem | What this version does | Test |
|---|---|---|
| Flat `package main`, gin, templates read from disk, Bootstrap and jQuery | `internal/config`, `internal/server`, UI embedded with `go:embed`, the reference CSS and JS | `TestEmbeddedWeb`, `TestPages` |
| WebRTC through `format/webrtcv3` | `format/webrtcv4` | `TestEndToEndWebRTC`, `TestEndToEndSinglePort` |
| `rtmp.Dial` plus a read loop beside the HTTP server | one `relay.Hub`; `Dial` is the source | `TestDialReadsLocalPublisher` |
| Config path fixed, unknown keys silent | `-config`, unknown keys warned, ports and `max_viewers` checked | `TestLoadConfigFromFile`, `TestParseWarnsOnUnknownKeys`, `TestParseErrors` |
| No viewer cap, no grid, no embed | `max_viewers` → 429, `/grid`, `?embed=1` | `TestMaxViewers`, `TestPages` |
| A bad offer or a missing URL panicked or said nothing | 400 with the reason; `POST /stream` errors are JSON | `TestReceiverRejectsBadOffer`, `TestStreamByURL` |
| A browser that leaves kept the viewer | muxer error or peer close releases it | `TestForwardStopsOnMuxerError`, `TestForwardStopsWhenPeerLeaves`, `TestEndToEndWebRTC` |
| AAC (the usual RTMP audio) killed the peer or hid the video | unsupported packets are skipped; `disable_audio` drops the track before the hub sees it | `TestForwardSkipsUnsupportedTracks`, `TestProjectCodecs`, `TestDialReadsLocalPublisher` |
| Several viewers blocked each other | fan-out is the relay queue; two pion clients share one stream | `TestEndToEndWebRTC` |
| TURN never reached the page | `ice_servers`, username and credential are used by the muxer and written into the page | `TestPages`, `TestReceiverEndpoint` |
| One shared WebRTC port | `webrtc_port` listens UDP and TCP; every peer uses that mux | `TestEndToEndSinglePort` |
| `POST /stream` raced on the stream map | the hub locks ephemeral streams | `TestStreamByURLConcurrent` |
| An unreachable URL looked like success | 502 with `connection refused` | `TestCodecEndpoint`, `TestDialUnreachable` |
| A non-RTMP URL was handed to an RTSP client | `Dial` rejects any scheme other than `rtmp` and `rtmps` | `TestDialRejectsNonRTMP` |

## Left open: missing in vdk

These need a change in [vdk](https://github.com/deepch/vdk). This project
does not modify it. Nothing below blocks the build: the exports used
(`relay.Hub`, `relay.Source`, `format/rtmp` `Dial`/`NewConn`/`Streams`/
`ReadPacket`, `format/webrtcv4`) are in v0.0.32.

| What vdk does not provide | What we do instead |
|---|---|
| `av/relay` accepts only RTSP (`DialRTSP`). `hub.Add` will store an `rtmp://` URL, and the default dialer will fail it | `relay.Options{Dial: server.Dial}` |
| `format/rtmp` has no `InsecureSkipVerify` on `DialTimeout` | `Dial` connects with `crypto/tls` when the scheme is `rtmps`, then `rtmp.NewConn` |
| `format/rtmp` has no per-connection debug flag and no `DisableAudio` | package `rtmp.Debug` when `debug` is set; audio codecs are dropped in `projectCodecs` |
| The FLV prober ignores `onMetaData`, so `Streams` waits for about 20 AV tags | the setup budget is 10 s, which a live publisher meets. Documented, not patched |
| No signal when a publisher sends a new sequence header mid-connection | the play ends, the hub reconnects, the player negotiates again |
| No RTMP-over-UDP client | `udp` is parsed and ignored |

A publisher that never marks a FLV key frame never starts a viewer. The
queue begins at a key frame on purpose.

## Left open: needs transcoding

The server forwards packets as is. Browsers' WebRTC plays H.264 (and H.265
where the browser offers it) with PCMA, PCMU or Opus. Anything else needs
a decoder and an encoder. RTMP publishers usually send AAC. Video still
plays; set `disable_audio` or transcode the audio to G.711 or Opus in
front (mediamtx + ffmpeg). The same limit covers MP3, MJPEG, VP8/VP9, and
H.264 in 4:4:4 or with B-frames.

## Left open: features outside this project

Kept small on purpose. [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb)
covers most of them.

Per-stream access control (put a reverse proxy with auth in front),
recording, server-side snapshots, a file as a source, two-way audio, and
publishing out to another RTMP server. This binary only plays.

## Not a bug in this project

| Report | Answer |
|---|---|
| No picture over the internet, or via ngrok | WebRTC needs a path between the browser and this server. Use STUN/TURN (`ice_servers`), or `webrtc_port` plus the public IP in `ice_candidates`. HTTP tunnels carry signalling only. The RTMP play connection is a separate TCP dial from this process to the RTMP server |
| Password with `@` fails | credentials go in the URL; percent-encode them |
| "VLC plays it" | VLC transcodes. WebRTC does not. Check the 415/502 body |
| The picture starts late | the server keeps one GOP, not a long buffer. Delay is the publisher's key-frame interval, plus the FLV probe of the first tags |
| `udp: true` did nothing | RTMP is TCP. The key exists so a config file has the same shape as the reference |
