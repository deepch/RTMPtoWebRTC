[English](README.md) · [Русский](README.ru.md) · **简体中文** · [Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · [Deutsch](README.de.md) · [Français](README.fr.md) · [日本語](README.ja.md)

# RTMPtoWebRTC

[![Go 1.26.0](https://img.shields.io/badge/Go-1.26.0-007d9c)](go.mod) [![MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

[指南](doc/guide.md) · [API](doc/api.md) · [配置](config.json) · [Compose](doc/compose.yaml) · [下载 v1.0.0](https://github.com/deepch/RTMPtoWebRTC/releases/tag/v1.0.0) (`./rtmptowebrtc -version`)

**媒体路径** · RTMP → WebRTC · H.264 / H.265 · G.711 / Opus

拉取已有的 RTMP 播放地址，供多个浏览器观看。

在浏览器里用 WebRTC 观看 RTMP。一个小的 Go 程序，没有 ffmpeg，没有
GStreamer，也不转码：发布端的 H.264/H.265 原样送到浏览器，延迟不到一秒。

> 若需要 HLS、MSE、REST API 和更多协议，请看
> [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb)。

- **马上出画。** 常连接流保留最近一个 GOP，新观众零点几秒内看到画面。
- **H.264 与 H.265 视频**，**G.711 与 Opus 音频**，不转码。源是 RTMP 或 RTMPS（TCP）。
- **进公网只开一个端口。** `webrtc_port` 把媒体收在同一个 UDP 和 TCP 端口；最严的网络用 TURN。
- **宫格、嵌入、手机。** 所有流在一页，给 iframe 用的裸播放器，手机上能用的布局。
- **小。** 一个静态二进制，界面嵌在里面，没有 cgo，没有 ffmpeg。

| 指南 | 架构 | API |
|---|---|---|
| [安装、网络、界面、嵌入、排错](doc/guide.md) | [数据流、生命周期和超时](doc/architecture.md) | [信令与示例](doc/api.md) |

## 快速开始

需要 Go 1.26 或更新（官方工具链，不是 gccgo）。

```bash
git clone https://github.com/deepch/RTMPtoWebRTC
cd RTMPtoWebRTC
# 把 RTMP 播放地址写进 config.json
go run .
```

打开 <http://127.0.0.1:8083>。界面嵌在二进制里，编好的程序在任何目录都能跑：

```bash
CGO_ENABLED=0 go build -o rtmptowebrtc .
./rtmptowebrtc -config /etc/rtmptowebrtc.json
```

Docker：

```bash
docker build -t rtmptowebrtc .
docker run --network host -v $PWD/config.json:/app/config.json rtmptowebrtc
```

WebRTC 媒体走运行时选定的 UDP 端口。Docker 请用 `--network host`，或用
`webrtc_port` 把所有观众放在一个端口上，发布它
（`-p 8443:8443/udp -p 8443:8443/tcp`），并把主机 IP 写进 `ice_candidates`。

## 怎么工作

```mermaid
flowchart LR
    pub["RTMP 服务器"] -- "RTMP" --> hub["relay.Hub<br/>每路一个会话"]
    hub --> gop[("GOP 缓存")]
    gop --> p1["WebRTC 对等端"] -- "SRTP" --> b1["浏览器"]
    gop --> p2["WebRTC 对等端"] -- "SRTP" --> b2["浏览器"]
```

1. 页面请求 `GET /stream/codec/{name}` 得知轨道。这会拉起按需流，并等到编解码器就绪（H.264 要等到 SPS 和 PPS）。
2. 浏览器把 SDP offer 发到 `POST /stream/receiver/{name}`。服务器应答；对等端连通后订阅一个观众，把包抄进 WebRTC。
3. 常连接流的观众从最近一个关键帧开始（流留着最后一个 GOP），所以马上有画面。按需流从下一个关键帧开始。落后的观众丢掉包，从下一个关键帧继续：画面不会花，也不会拖住别人。
4. 浏览器离开后，对等端关闭，观众释放。按需流在 20 秒没有观众后断开 RTMP；常连接流会一直重连。

图在 [doc/architecture.md](doc/architecture.md)。

三个包：

| 包 | 工作 |
|---|---|
| `internal/config` | `config.json`：解析、默认值、校验 |
| vdk `av/relay` | 重连，以及把包分给观众（vdk `av/pubsub`）。默认拨号器是 RTSP，所以这里传入自己的 |
| `internal/server` | 页面、信令、CORS、RTMP 播放会话（vdk `format/rtmp`）、包 → vdk `webrtcv4` 封装 |

`main.go` 把它们接上，并处理标志与退出。

这个进程**播放** RTMP 地址。它不接收推流。`url` 指向编码器正在推送的 RTMP 服务器（mediamtx、nginx-rtmp、SRS）。

## 配置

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

| 键 | 含义 |
|---|---|
| `http_port` | 监听地址，`:8083` 或 `127.0.0.1:8083` |
| `ice_servers` | STUN/TURN 地址。服务器**和**播放页都用它 |
| `ice_username`、`ice_credential` | TURN 凭据 |
| `ice_candidates` | 要宣告的公网 IP（Docker 桥、云主机、一对一 NAT） |
| `webrtc_port` | 所有观众共用一个端口，UDP 和 TCP（ICE-TCP）。不要和端口范围一起用 |
| `webrtc_port_min`、`webrtc_port_max` | 媒体 UDP 范围，两个都写或都不写，且 min < max |
| `cross_origin_domains` | CORS 来源。空：任意来源，不带凭据 |
| `url` | `rtmp://` 或 `rtmps://` 播放地址。密码里的 `@` 写成 `%40`。省略端口时 `rtmps` 用 443。写法见[指南](doc/guide.md#stream-urls) |
| `on_demand` | 只在有人看的时候连接 RTMP |
| `disable_audio` | 不提供音轨。RTMP 的音频常常是 AAC，浏览器播不了；视频仍然提供 |
| `max_viewers` | 同时观看的浏览器数，0 为不限制；超出返回 429 |
| `udp` | 接受此键，但忽略。RTMP 是 TCP |
| `insecure_tls` | `rtmps://`：接受自签证书 |
| `debug` | 记录 RTMP 命令。vdk `format/rtmp` 的调试开关是整个进程一份 |

未知的键会在启动时警告。没有配置文件时用标志：
`-listen :8083 -udp_min 50000 -udp_max 50100 -ice_server stun:...`。
`-config 路径` 指定文件。

## HTTP API

| 请求 | 应答 |
|---|---|
| `GET /` | 重定向到第一个流的播放页 |
| `GET /stream/player/{name}` | 播放页；`?embed=1` 是给 `<iframe>` 的裸播放器 |
| `GET /grid` | 所有流一页；`?streams=a,b` 只选其中几个 |
| `GET /stream/codec/{name}` | `[{"Type":"video"},{"Type":"audio"}]`，每个能播的轨道一项 |
| `POST /stream/receiver/{name}` 表单 `data` = base64 的 SDP offer | base64 的 SDP answer |
| `POST /stream` 表单 `url`、`sdp64` | `{"tracks":["video"],"sdp64":"..."}`，可用于任意 RTMP 地址 |

错误码和浏览器示例见 [doc/api.md](doc/api.md)。

错误带状态码和一句话：404 没有这个流，400 offer 不对，415 没有能播的轨道，502 RTMP 服务器连不上。要把流嵌进自己的页面，按 `/stream/codec` 的轨道各加一个 transceiver，把 offer 发到 `/stream/receiver`，再设置 answer，和 [`web/static/js/app.js`](web/static/js/app.js) 一样。

`POST /stream` 会连到客户端给出的地址。不要把它暴露到不受信任的网络。

## 限制

- **编码。** 视频：H.264、H.265。音频：PCMA、PCMU、Opus。AAC、MP3、MJPEG 需要转码，会被跳过；没有任何能播的轨道时返回 415。常见 RTMP 是 H.264 + AAC：有画面，没有声音。把音频改成 G.711 或 Opus，或在前面放转码器（mediamtx + ffmpeg）。
- **H.265 取决于浏览器。** Chrome/Edge 和 Safari 能播，Firefox 不能。发布端必须发 Enhanced RTMP（hvc1）。要兼容所有浏览器就用 H.264。
- **H.264 档次。** 浏览器只解 4:2:0，最好不要 B 帧（ffmpeg：`-profile:v baseline -bf 0 -pix_fmt yuv420p`）。
- **RTMP 是 TCP。** 没有 RTP over UDP。`udp` 被忽略。TLS 用 `rtmps://`。
- **编码探测。** vdk 的 FLV 探测器不把 `onMetaData` 当成“编码已知”，所以第一次应答要等到大约 20 个媒体标签。直播发布端不到一秒就能过。
- **网络。** WebRTC 需要浏览器和本服务器之间的 UDP 路径。在公网、NAT 后或 Docker 里，要用 STUN，常常还要 TURN，或者转发 `webrtc_port` 并把公网 IP 写进 `ice_candidates`。

[doc/issues.md](doc/issues.md) 说明这一版覆盖了什么，以及 [vdk](https://github.com/deepch/vdk) 还缺什么。

## 开发

```bash
go test -race -short ./...   # 单元测试
go test -race ./...          # 再加上 WebRTC 端到端测试
```

端到端测试会跑一个真实的 pion 客户端，也包括单一 `webrtc_port` 上的 UDP 和 TCP。RTMP 拨号器用进程内的发布端测试，不用摄像头。

## 许可

MIT。作者：[deepch](https://github.com/deepch)（流媒体），
[vdalex25](https://github.com/vdalex25)（网页）。

## 本地运行 · Go 1.26.0+

请使用自己的测试源。将凭据保存在仓库之外，每次只启动一个服务器。 共享服务前请改用自己的媒体源地址。

```sh
git clone https://github.com/deepch/RTMPtoWebRTC.git
cd RTMPtoWebRTC
go run . -config config.json
```

### 配置 · [config.json](config.json)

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

打开下方页面。若没有画面，请检查首个关键帧、编解码器支持和防火墙规则。

<http://127.0.0.1:8083/stream/player/H264_AAC> · [API](doc/api.md) `GET /stream/codec/H264_AAC`

使用关键帧间隔较短的 H.264。使用 WebRTC 时，即使 HTTP 正常也要检查 ICE 连接。

### Docker Compose · Linux

在本地构建镜像。Compose 示例使用 Linux 主机网络，请在私有网络中运行。

```sh
docker compose -f doc/compose.yaml up --build
```

容器中的回环地址指向容器自身。若媒体源在宿主机，请在私有配置副本中使用可达的地址。

使用桥接网络时，在 server 下设置以下字段，并在 ice_candidates 中填写可达的宿主机地址。 `webrtc_port=8443`.

```sh
docker build -t rtmptowebrtc:local .
docker run --rm -p 8083:8083 -p 8443:8443/udp -p 8443:8443/tcp -v "$PWD/config.json:/app/config.json:ro" rtmptowebrtc:local
```

### 开发

```sh
go test -short ./...
python3 .github/check_docs.py
```

相关项目 · [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb) · [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC) · [vdk](https://github.com/deepch/vdk) · [MIT](LICENSE)
