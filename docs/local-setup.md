# ローカルでの動かし方

必要なもの: Docker (Docker Compose)。

## 起動する

```shell
# 起動する (初回はデータが自動で入る)
$ make up

# 動作確認
$ curl 'localhost:8080/series?limit=2'
$ curl 'localhost:8080/seasons?limit=5&seriesId=374-745'
$ curl 'localhost:8080/episodes?limit=3&offset=0&seasonId=374-745_s1&seriesId=374-745'
```

コードを保存すると、[air](https://github.com/air-verse/air) が数秒で作り直して入れ替える (ホットリロード)。再ビルドのために `make up` を打ち直す必要はない。初回は、ビルドに少し時間がかかる。

## Make コマンド

`make help` で、コマンドの一覧を表示できる。

| コマンド | 内容 |
| -------- | ---- |
| `make up` | 全部を起動する (コードを保存すると、自動で作り直して入れ替える) |
| `make down` | 停止する |
| `make reset` | データを最初の状態に戻して、起動し直す |
| `make logs` | アプリのログを見る |
| `make slowlog` | スロークエリログを見る (100ms 超のクエリが記録される) |
| `make mysql` | MySQL に接続する |
| `make run-local` | アプリだけをホストで動かす (先に `docker compose up -d mysql valkey external-api` が必要) |
| `make test` | テストを実行する (Docker 上) |
| `make test-race` | データ競合の検出付きでテストを実行する (Docker 上。`make up` は不要) |
| `make fmt` | コードを整形する (`go fmt`、Docker 上) |
| `make lint` | 静的解析を実行する (`go vet`、Docker 上) |
| `make generate` | `go generate` を実行する |
| `make k6` | k6 で負荷をかける (`make k6 TARGET_RATE=2` のように、毎秒の実行回数を下げられる。既定は 20) |
| `make k6-singleflight` | singleflight の有無を比べる k6 シナリオを流す |
| `make ec2` | 負荷試験用 EC2 に SSM で入る。事前に `.env.local` に `GITHUB_ID=<自分の GitHub ID>` を書いておく |
