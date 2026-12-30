[English](README.md) · [Русский](README.ru.md) · [简体中文](README.zh-CN.md) · [Español](README.es.md) · **Português (Brasil)** · [Deutsch](README.de.md) · [Français](README.fr.md) · [日本語](README.ja.md)

# RTMPtoWebRTC

[![Go 1.26.0](https://img.shields.io/badge/Go-1.26.0-007d9c)](go.mod) [![MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

[Guia](doc/guide.md) · [API](doc/api.md) · [Configuração](config.json) · [Compose](doc/compose.yaml) · [Downloads v1.0.0](https://github.com/deepch/RTMPtoWebRTC/releases/tag/v1.0.0) (`./rtmptowebrtc -version`)

**Fluxo de mídia** · RTMP → WebRTC · H.264 / H.265 · G.711 / Opus

Distribua um fluxo de uma URL de reprodução RTMP para vários navegadores.

Assista a um fluxo RTMP no navegador via WebRTC. Um binário Go pequeno, sem
ffmpeg, sem GStreamer e sem transcodificar: H.264/H.265 do publicador chega
ao navegador como está, com latência abaixo de um segundo.

> Para HLS, MSE, uma API REST e mais protocolos, veja
> [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb).

- **Começo imediato.** Fluxos sempre ligados guardam o último GOP, então um
  espectador novo vê imagem em uma fração de segundo.
- **Vídeo H.264 e H.265**, **áudio G.711 e Opus**, sem transcodificar. A fonte
  é RTMP ou RTMPS (TCP).
- **Uma porta para a internet.** `webrtc_port` põe toda a mídia numa porta UDP
  e TCP; TURN para as redes mais fechadas.
- **Grade, incorporar, celular.** Todos os fluxos numa página, um player nu
  para iframes e um layout que funciona no telefone.
- **Pequeno.** Um binário estático com a interface dentro, sem cgo e sem ffmpeg.

| Guia | Arquitetura | API |
|---|---|---|
| [instalação, rede, interface, incorporar, falhas](doc/guide.md) | [diagramas do fluxo, do ciclo e dos prazos](doc/architecture.md) | [sinalização com exemplos](doc/api.md) |

## Começo rápido

É preciso Go 1.26 ou mais novo (a cadeia oficial, não gccgo).

```bash
git clone https://github.com/deepch/RTMPtoWebRTC
cd RTMPtoWebRTC
# coloque a URL de reprodução RTMP em config.json
go run .
```

Abra <http://127.0.0.1:8083>. A interface vai dentro do binário, então o
executável roda de qualquer diretório:

```bash
CGO_ENABLED=0 go build -o rtmptowebrtc .
./rtmptowebrtc -config /etc/rtmptowebrtc.json
```

Docker:

```bash
docker build -t rtmptowebrtc .
docker run --network host -v $PWD/config.json:/app/config.json rtmptowebrtc
```

A mídia WebRTC sai por portas UDP escolhidas na hora. No Docker use
`--network host`, ou junte todos os espectadores numa porta com `webrtc_port`,
publique-a (`-p 8443:8443/udp -p 8443:8443/tcp`) e ponha o IP do host em
`ice_candidates`.

## Como funciona

```mermaid
flowchart LR
    pub["servidor RTMP"] -- "RTMP" --> hub["relay.Hub<br/>uma sessão por fluxo"]
    hub --> gop[("cache GOP")]
    gop --> p1["par WebRTC"] -- "SRTP" --> b1["navegador"]
    gop --> p2["par WebRTC"] -- "SRTP" --> b2["navegador"]
```

1. A página pede `GET /stream/codec/{name}` para saber as faixas. Isso liga um
   fluxo sob demanda e espera os codecs (no H.264, até haver SPS e PPS).
2. O navegador manda a oferta SDP para `POST /stream/receiver/{name}`. O
   servidor responde; com o par ligado, inscreve um espectador e copia pacotes
   para o WebRTC.
3. Quem assiste um fluxo sempre ligado começa no último quadro-chave. Sob
   demanda, no próximo. Quem atrasa perde pacotes e retoma no quadro-chave
   seguinte: não mostra imagem quebrada nem segura os outros.
4. Quando o navegador sai, o par fecha e o espectador é liberado. Um fluxo sob
   demanda desliga do RTMP após 20 s sem espectadores; um sempre ligado
   reconecta para sempre.

Os diagramas estão em [doc/architecture.md](doc/architecture.md).

Três pacotes:

| Pacote | Função |
|---|---|
| `internal/config` | `config.json`: leitura, padrões, validação |
| vdk `av/relay` | reconexão e fan-out (vdk `av/pubsub`). O discador padrão é RTSP, então este processo passa o seu |
| `internal/server` | páginas, sinalização, CORS, sessão de reprodução RTMP (vdk `format/rtmp`), pacotes → muxer vdk `webrtcv4` |

`main.go` liga tudo e trata as flags e o desligamento.

Este processo **reproduz** uma URL RTMP. Ele não aceita publicadores. `url`
aponta para um servidor RTMP (mediamtx, nginx-rtmp, SRS) no qual o encoder
publica.

## Configuração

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

| Chave | Significado |
|---|---|
| `http_port` | endereço, `:8083` ou `127.0.0.1:8083` |
| `ice_servers` | URLs STUN/TURN. O servidor **e** o player usam as mesmas |
| `ice_username`, `ice_credential` | credenciais TURN |
| `ice_candidates` | IPs públicos a anunciar (ponte Docker, VM, NAT 1:1) |
| `webrtc_port` | uma porta para todos, UDP e TCP (ICE-TCP). Não junto com a faixa |
| `webrtc_port_min`, `webrtc_port_max` | faixa UDP da mídia; as duas ou nenhuma, min < max |
| `cross_origin_domains` | origens CORS. Vazio: qualquer uma, sem credenciais |
| `url` | URL de reprodução `rtmp://` ou `rtmps://`. Codifique `@` da senha como `%40`. Sem porta, `rtmps` usa 443. Formas: [guia](doc/guide.md#stream-urls) |
| `on_demand` | conectar ao RTMP só enquanto alguém assiste |
| `disable_audio` | não oferecer áudio. RTMP costuma trazer AAC, que o navegador não toca; o vídeo continua |
| `max_viewers` | navegadores ao mesmo tempo; 0 é sem limite; o excesso recebe 429 |
| `udp` | aceita e ignora. RTMP é TCP |
| `insecure_tls` | `rtmps://`: aceitar certificado autoassinado |
| `debug` | registrar o diálogo RTMP. Em vdk `format/rtmp` a flag é do processo inteiro |

Chaves desconhecidas são avisadas na partida. Sem arquivo, o servidor usa
flags: `-listen :8083 -udp_min 50000 -udp_max 50100 -ice_server stun:...`.
`-config caminho` escolhe o arquivo.

## API HTTP

| Pedido | Resposta |
|---|---|
| `GET /` | redireciona ao player do primeiro fluxo |
| `GET /stream/player/{name}` | página; `?embed=1` é o player nu para um `<iframe>` |
| `GET /grid` | todos os fluxos; `?streams=a,b` escolhe alguns |
| `GET /stream/codec/{name}` | `[{"Type":"video"},{"Type":"audio"}]`, uma entrada por faixa reproduzível |
| `POST /stream/receiver/{name}` campo `data` = oferta SDP em base64 | resposta SDP em base64 |
| `POST /stream` campos `url`, `sdp64` | `{"tracks":["video"],"sdp64":"..."}` para qualquer URL RTMP |

Códigos e um exemplo no navegador: [doc/api.md](doc/api.md).

Erros voltam com código e texto: 404 fluxo desconhecido, 400 oferta ruim,
415 nenhuma faixa reproduzível, 502 o servidor RTMP não responde. Para
incorporar, acrescente um transceiver por faixa de `/stream/codec`, envie a
oferta a `/stream/receiver` e aplique a resposta, como em
[`web/static/js/app.js`](web/static/js/app.js).

`POST /stream` conecta na URL que o cliente mandar. Não exponha isso a uma
rede que você não controla.

## Limites

- **Codecs.** Vídeo: H.264, H.265. Áudio: PCMA, PCMU, Opus. AAC, MP3 e MJPEG
  precisam de transcodificação e são pulados; um fluxo sem faixa reproduzível
  responde 415. O RTMP comum é H.264 + AAC: há imagem e não há áudio. Passe o
  áudio para G.711 ou Opus, ou ponha um transcodificador na frente.
- **H.265 depende do navegador.** Chrome/Edge e Safari reproduzem; Firefox não.
  O publicador precisa enviar Enhanced RTMP (hvc1). Use H.264 para todos.
- **Perfil H.264.** Navegadores decodificam 4:2:0 e ficam melhores sem quadros B
  (`-profile:v baseline -bf 0 -pix_fmt yuv420p`).
- **RTMP é TCP.** Não há RTP sobre UDP. `udp` é ignorado. TLS é `rtmps://`.
- **Sondagem de codecs.** O sondador FLV do vdk não trata `onMetaData` como
  suficiente, então a primeira resposta espera cerca de 20 tags. Um publicador
  ao vivo passa disso em menos de um segundo.
- **Rede.** WebRTC precisa de um caminho UDP entre o navegador e este servidor.
  Na internet, atrás de NAT ou no Docker, use STUN, muitas vezes TURN, ou
  `webrtc_port` encaminhado e o IP público em `ice_candidates`.

[doc/issues.md](doc/issues.md) diz o que esta versão cobre e o que falta no
[vdk](https://github.com/deepch/vdk).

## Desenvolvimento

```bash
go test -race -short ./...   # testes de unidade
go test -race ./...          # mais os testes WebRTC de ponta a ponta
```

Esses testes sobem um cliente pion de verdade, também pela única
`webrtc_port`, em UDP e em TCP. O discador RTMP é testado contra um
publicador no mesmo processo, não contra uma câmera.

## Licença

MIT. Autores: [deepch](https://github.com/deepch) (vídeo),
[vdalex25](https://github.com/vdalex25) (web).

## Início local · Go 1.26.0+

Use uma fonte de teste própria. Guarde as credenciais fora do repositório. Execute um servidor por vez. Substitua o exemplo pela sua fonte antes de compartilhar o serviço.

```sh
git clone https://github.com/deepch/RTMPtoWebRTC.git
cd RTMPtoWebRTC
go run . -config config.json
```

### Configuração · [config.json](config.json)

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

Abra a página abaixo. Se não houver imagem, confira o primeiro quadro-chave, o codec e o firewall.

<http://127.0.0.1:8083/stream/player/H264_AAC> · [API](doc/api.md) `GET /stream/codec/H264_AAC`

Use H.264 com quadros-chave frequentes. Com WebRTC, verifique o ICE mesmo quando o HTTP funcionar.

### Docker Compose · Linux

Crie a imagem localmente. O exemplo do Compose usa a rede do host no Linux. Use uma rede privada.

```sh
docker compose -f doc/compose.yaml up --build
```

Dentro do contêiner, o endereço de loopback aponta para o próprio contêiner. Para uma fonte no host, use um endereço acessível em uma cópia privada da configuração.

Na rede bridge, defina estes campos em server e informe um endereço acessível do host em ice_candidates. `webrtc_port=8443`.

```sh
docker build -t rtmptowebrtc:local .
docker run --rm -p 8083:8083 -p 8443:8443/udp -p 8443:8443/tcp -v "$PWD/config.json:/app/config.json:ro" rtmptowebrtc:local
```

### Desenvolvimento

```sh
go test -short ./...
python3 .github/check_docs.py
```

Projetos relacionados · [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb) · [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC) · [vdk](https://github.com/deepch/vdk) · [MIT](LICENSE)
