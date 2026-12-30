[English](README.md) · [Русский](README.ru.md) · [简体中文](README.zh-CN.md) · [Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · [Deutsch](README.de.md) · [Français](README.fr.md) · **日本語**

# RTMPtoWebRTC

[![Go 1.26.0](https://img.shields.io/badge/Go-1.26.0-007d9c)](go.mod) [![MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

[ガイド](doc/guide.md) · [API](doc/api.md) · [設定](config.json) · [Compose](doc/compose.yaml) · [ダウンロード v1.0.0](https://github.com/deepch/RTMPtoWebRTC/releases/tag/v1.0.0) (`./rtmptowebrtc -version`)

**メディアの流れ** · RTMP → WebRTC · H.264 / H.265 · G.711 / Opus

Pull an existing RTMP playback URL and share it with browser viewers.

RTMP をブラウザで WebRTC 再生します。小さな Go のバイナリ一つで、ffmpeg も
GStreamer もトランスコードも使いません。配信元の H.264/H.265 をそのまま渡し、
遅延は 1 秒未満です。

> HLS、MSE、REST API や他のプロトコルは
> [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb) を見てください。

- **すぐ映る。** 常時接続のストリームは直前の GOP を持つので、新しい視聴者は一瞬で映像を得ます。
- **H.264 と H.265 の映像**、**G.711 と Opus の音声**を変換せずに通します。入力は RTMP または RTMPS（TCP）です。
- **インターネットへはポート一つ。** `webrtc_port` がメディアを一つの UDP と TCP に集めます。厳しい網では TURN。
- **グリッド、埋め込み、携帯。** 全ストリームを 1 ページに、iframe 用の素のプレーヤー、電話でも使える配置。
- **小さい。** UI を埋め込んだ静的バイナリ一つ。cgo も ffmpeg もありません。

| 手引き | 構成 | API |
|---|---|---|
| [導入、ネットワーク、画面、埋め込み、切り分け](doc/guide.md) | [データの流れ、寿命、タイムアウト](doc/architecture.md) | [シグナリングと例](doc/api.md) |

## はじめに

Go 1.26 以降が要ります（公式のツールチェーン。gccgo ではありません）。

```bash
git clone https://github.com/deepch/RTMPtoWebRTC
cd RTMPtoWebRTC
# config.json に RTMP の再生 URL を書く
go run .
```

<http://127.0.0.1:8083> を開きます。UI はバイナリに入っているので、ビルドしたファイルはどのディレクトリからでも動きます。

```bash
CGO_ENABLED=0 go build -o rtmptowebrtc .
./rtmptowebrtc -config /etc/rtmptowebrtc.json
```

Docker:

```bash
docker build -t rtmptowebrtc .
docker run --network host -v $PWD/config.json:/app/config.json rtmptowebrtc
```

WebRTC のメディアは実行時に選んだ UDP ポートを使います。Docker では
`--network host` にするか、`webrtc_port` で視聴者を一つのポートにまとめ、そのポートを公開し
（`-p 8443:8443/udp -p 8443:8443/tcp`）、ホストの IP を `ice_candidates` に書きます。

## 動き

```mermaid
flowchart LR
    pub["RTMP サーバ"] -- "RTMP" --> hub["relay.Hub<br/>ストリームごとに 1 セッション"]
    hub --> gop[("GOP キャッシュ")]
    gop --> p1["WebRTC ピア"] -- "SRTP" --> b1["ブラウザ"]
    gop --> p2["WebRTC ピア"] -- "SRTP" --> b2["ブラウザ"]
```

1. ページは `GET /stream/codec/{name}` でトラックを尋ねます。オンデマンドのストリームが始まり、コーデックが分かるまで待ちます（H.264 なら SPS と PPS）。
2. ブラウザは SDP offer を `POST /stream/receiver/{name}` に送ります。サーバが答え、ピアが繋がってから視聴者を購読し、パケットを WebRTC にコピーします。
3. 常時接続の視聴者は直前のキーフレームから始まります（ストリームが最後の GOP を持っているため）。オンデマンドは次のキーフレームから。遅れた視聴者はパケットを捨て、次のキーフレームから再開します。壊れた絵は出さず、他の視聴者を止めません。
4. ブラウザが離れるとピアを閉じ、視聴者を解放します。オンデマンドは視聴者が 20 秒いなければ RTMP を切ります。常時接続は切れてもつなぎ直します。

図は [doc/architecture.md](doc/architecture.md) にあります。

三つのパッケージ:

| パッケージ | 仕事 |
|---|---|
| `internal/config` | `config.json` の解析、既定値、検証 |
| vdk `av/relay` | 再接続と視聴者への分配（vdk `av/pubsub`）。既定のダイヤラは RTSP なので、ここでは独自のものを渡します |
| `internal/server` | ページ、シグナリング、CORS、RTMP 再生セッション（vdk `format/rtmp`）、パケット → vdk `webrtcv4` の muxer |

`main.go` がこれらを結び、フラグと終了を扱います。

このプロセスは RTMP の URL を**再生**します。配信の受け口ではありません。`url` には、エンコーダが送っている RTMP サーバ（mediamtx、nginx-rtmp、SRS）を書きます。

## 設定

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

| キー | 意味 |
|---|---|
| `http_port` | 待ち受け、`:8083` または `127.0.0.1:8083` |
| `ice_servers` | STUN/TURN の URL。サーバ**と**プレーヤーの両方が使います |
| `ice_username`、`ice_credential` | TURN の資格情報 |
| `ice_candidates` | 告知する公開 IP（Docker ブリッジ、クラウド VM、1:1 NAT） |
| `webrtc_port` | 全視聴者で一つのポート、UDP と TCP（ICE-TCP）。範囲とは同時に使えません |
| `webrtc_port_min`、`webrtc_port_max` | メディアの UDP 範囲。両方か、どちらも無しか。min < max |
| `cross_origin_domains` | CORS のオリジン。空なら任意、資格情報なし |
| `url` | `rtmp://` または `rtmps://` の再生 URL。パスワードの `@` は `%40`。ポートを省くと `rtmps` は 443。形は[手引き](doc/guide.md#stream-urls) |
| `on_demand` | 誰かが見ている間だけ RTMP に繋ぐ |
| `disable_audio` | 音声トラックを出さない。RTMP の音声は AAC が多いがブラウザは再生できない。映像は残る |
| `max_viewers` | 同時のブラウザ数。0 は無制限。超えると 429 |
| `udp` | キーは受け取るが無視する。RTMP は TCP |
| `insecure_tls` | `rtmps://` で自己署名証明書を受け入れる |
| `debug` | RTMP のコマンドを記録する。vdk `format/rtmp` のフラグはプロセスに一つ |

未知のキーは起動時に警告します。設定ファイルが無いときはフラグで起きます:
`-listen :8083 -udp_min 50000 -udp_max 50100 -ice_server stun:...`。
`-config パス` でファイルを選びます。

## HTTP API

| リクエスト | 応答 |
|---|---|
| `GET /` | 最初のストリームのプレーヤーへリダイレクト |
| `GET /stream/player/{name}` | ページ。`?embed=1` は `<iframe>` 用の素のプレーヤー |
| `GET /grid` | すべてのストリーム。`?streams=a,b` で選ぶ |
| `GET /stream/codec/{name}` | `[{"Type":"video"},{"Type":"audio"}]`。再生できるトラックごとに一つ |
| `POST /stream/receiver/{name}` の `data` = base64 の SDP offer | base64 の SDP answer |
| `POST /stream` の `url` と `sdp64` | `{"tracks":["video"],"sdp64":"..."}`。任意の RTMP URL |

状態コードとブラウザの例は [doc/api.md](doc/api.md)。

エラーは状態コードと一文です。404 は未知のストリーム、400 は悪い offer、415 は再生できるトラックが無い、502 は RTMP サーバに届かない。自分のページに埋め込むには、`/stream/codec` のトラックごとに transceiver を足し、offer を `/stream/receiver` に送り、answer をセットします。[`web/static/js/app.js`](web/static/js/app.js) と同じです。

`POST /stream` はクライアントが送った URL に繋ぎます。信用できないネットワークには出さないでください。

## 制限

- **コーデック。** 映像は H.264 と H.265。音声は PCMA、PCMU、Opus。AAC、MP3、MJPEG はトランスコードが要るので飛ばします。再生できるトラックが無ければ 415。よくある RTMP は H.264 + AAC で、絵は出て音は出ません。音声を G.711 か Opus にするか、前にトランスコーダ（mediamtx + ffmpeg）を置きます。
- **H.265 はブラウザ次第。** Chrome/Edge と Safari は再生し、Firefox はしません。配信は Enhanced RTMP（hvc1）である必要があります。どのブラウザでも見るなら H.264。
- **H.264 のプロファイル。** ブラウザは 4:2:0 だけを復号し、B フレームは避けます（ffmpeg なら `-profile:v baseline -bf 0 -pix_fmt yuv420p`）。
- **RTMP は TCP。** RTP over UDP はありません。`udp` は無視します。TLS は `rtmps://`。
- **コーデックの探査。** vdk の FLV プローバは `onMetaData` を「コーデックが分かった」とは扱わないので、最初の応答はメディアタグがおよそ 20 個届くまで待ちます。ライブの配信なら 1 秒未満です。
- **ネットワーク。** WebRTC にはブラウザとこのサーバの間の UDP 経路が要ります。インターネット、NAT の向こう、Docker では STUN、しばしば TURN、または転送した `webrtc_port` と `ice_candidates` の公開 IP。

[doc/issues.md](doc/issues.md) に、この版が扱うことと [vdk](https://github.com/deepch/vdk) に足りないことを書いてあります。

## 開発

```bash
go test -race -short ./...   # 単体テスト
go test -race ./...          # 加えて WebRTC のエンドツーエンド
```

エンドツーエンドは本物の pion クライアントを使い、単一の `webrtc_port` を UDP と TCP の両方で試します。RTMP のダイヤラはプロセス内の配信で試し、カメラは使いません。

## ライセンス

MIT。作者: [deepch](https://github.com/deepch)（配信）、
[vdalex25](https://github.com/vdalex25)（ウェブ）。

## ローカルで起動 · Go 1.26.0+

自分のテスト用ソースを使い、認証情報はリポジトリの外に保存します。サーバーは一度に一つだけ起動します。 共有前に自分のソースのアドレスに変更します。

```sh
git clone https://github.com/deepch/RTMPtoWebRTC.git
cd RTMPtoWebRTC
go run . -config config.json
```

### 設定 · [config.json](config.json)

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

下記のページを開きます。映像が出ない場合は最初のキーフレーム、コーデック対応、ファイアウォールを確認してください。

<http://127.0.0.1:8083/stream/player/H264_AAC> · [API](doc/api.md) `GET /stream/codec/H264_AAC`

キーフレーム間隔の短い H.264 を使います。WebRTC では HTTP が動作しても ICE 接続を確認してください。

### Docker Compose · Linux

イメージをローカルでビルドします。Compose の例は Linux のホストネットワークを使います。プライベートネットワークで実行します。

```sh
docker compose -f doc/compose.yaml up --build
```

コンテナ内のループバックはコンテナ自身を指します。ホスト上のソースには接続できるアドレスを設定ファイルのコピーに指定します。

ブリッジでは server に次の項目を設定し、ice_candidates に接続可能なホストのアドレスを指定します。 `webrtc_port=8443`.

```sh
docker build -t rtmptowebrtc:local .
docker run --rm -p 8083:8083 -p 8443:8443/udp -p 8443:8443/tcp -v "$PWD/config.json:/app/config.json:ro" rtmptowebrtc:local
```

### 開発

```sh
go test -short ./...
python3 .github/check_docs.py
```

関連プロジェクト · [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb) · [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC) · [vdk](https://github.com/deepch/vdk) · [MIT](LICENSE)
