# paracell-factory

`paracell-factory` は、GitHub Projects のボードからのチケットの取得、キュー登録、開始、実装、完了までを Temporal で回す worker です。Temporal サーバーは別に起動しておきます。

paracell と同じリポジトリにありますが、別の Go モジュール（`github.com/hgsg11/paracell/factory`）で、paracell のモジュールを require しません。paracell は外部のシステムとして扱い、`gh` や `claude` と同じく PATH の `paracell` コマンドを呼びます。paracell との約束は次の 3 つだけです。

- 呼ぶコマンドと引数

  | すること | コマンド |
  | --- | --- |
  | チケットを開始する | `paracell start <issue> --headless` |
  | チケットを完了する | `paracell done <issue>` |
  | チケットを中止する | `paracell abandon <issue>` |
  | 開始前のチケットをキューから外す | `paracell dequeue <issue>` |

- 終了コード。0 なら成功（`start` は開始済みも成功）、0 以外なら失敗で、標準エラーの内容をエラーに付けます。`paracell start` が待ちで開始しなかったのか、ほかのエラーなのかは区別しません。
- 開始したチケットの Cell のディレクトリが `<プロジェクトのルート>/.paracell/cells/<issue>` にあること（[README](../README.md#ファイル)）。

キュー登録は、headless の `claude -p` が paracell-queue スキルで `paracell queue` を呼んで行います。

| workflow | ID | 起動 | すること |
| --- | --- | --- | --- |
| enqueue | Schedule `paracell-enqueue` | 5 分ごと（前の回が動いていれば飛ばす） | ボードを読む。Status が「実装待ち」で、`ticket-<issue>` が動いておらず、失敗ラベルの付いていない open な issue を古い順に、headless の `claude -p` が paracell-queue スキルでキューに登録し、agent が `queued` と報告したら `ticket.enqueued` を発行する。動いている `ticket-<issue>` のうち、カードを「計画中」か「実装対象外」に戻されたものには `ticket.withdraw` を、not planned で閉じられたものには `ticket.not-planned` を送り、`ticket-<issue>` の動いていない not planned の issue はカードを「実装対象外」にする |
| dispatch | `dispatch` | `ticket-<issue>` がカードを「キュー済み」にした後に出す `dispatch.requested`・`ticket.finished` と、Schedule `paracell-dispatch`（1 時間ごと） | 動いている `ticket-<issue>` をボードの列で待ち（「キュー済み」）と開始済み（「実装中」「PRレビュー中」）に分け、`maxImplementing` から開始済みの数を引いた数まで、待ちのチケットをボードの順に `paracell start <issue> --headless` で開始し、`ticket.started` を発行する。開始に失敗したチケットは飛ばして次へ進み、「キュー済み」に残って次の回にまた試す |
| ticket | `ticket-<issue>` | `ticket.enqueued` / `ticket.started` | カードを「キュー済み」にしてから `dispatch.requested` を発行する。Cell のディレクトリで `claude -p` に実装から PR 作成までを任せ、`reviewPollInterval` ごとに PR の状態を読む。PR のコメントとレビューは読まず、agent を `--resume` で再開するのは `ticket.instruct` の指示だけ。merged なら `paracell done`、closed なら `paracell abandon` で終える。手順の節目でボードの Status を書く |

どのチケットを扱っているかは、動いている `ticket-<issue>` で決まります。enqueue と dispatch は、Temporal の一覧（`WorkflowType = "ticket" AND ExecutionStatus = "Running"`）でその issue 番号を求めます。paracell に、どのチケットが登録済みかは聞きません。

チケットの状態はボードの Status 列で見ます。状態の正本はボードのカードで、Temporal の workflow は状態を持ちません（query `status` と Search Attribute `TicketStatus` はありません）。factory は手順の節目でカードを次の列に置き、すでにその列なら書きません。人がカードを動かしても factory は書き戻さず、動かした先がそのまま状態になります。

| Status | 置く人 | factory が置くとき |
| --- | --- | --- |
| 計画中 | 人 | 置かない（チケットにしない） |
| 実装待ち | 人 | 置かない（factory がここから拾う） |
| キュー済み | factory | `ticket-<issue>` が始まったとき |
| 実装中 | factory | dispatch が開始したとき |
| PRレビュー中 | factory | agent が PR を作ったとき |
| Done | factory | PR が merged になり `paracell done` で終えたとき |
| 実装対象外 | 人または factory | not planned で閉じられたとき、PR が closed で `paracell abandon` したとき |

動いている `ticket-<issue>` は Temporal で一覧できます。

```sh
temporal workflow list --query 'WorkflowType = "ticket" AND ExecutionStatus = "Running"'
```

## インストール

```sh
go install github.com/hgsg11/paracell/factory/cmd/paracell-factory@latest
```

リリースには `paracell-factory_<os>_<arch>.tar.gz` があります。Nix では `nix build github:hgsg11/paracell#paracell-factory` でビルドできます。`paracell`、`gh`、`claude` は別に入れて PATH に置きます。

## 起動する

1. Temporal サーバーを起動する。

   ```sh
   temporal server start-dev
   ```

2. `paracell.yaml` の隣に `paracell-factory.yaml` を置く。paracell はこのファイルを読みません。

   ```yaml
   tickets:
     provider: github              # github のみ
     repository: hgsg11/paracell   # 必須
     project:                      # 必須。個人アカウントのボード
       owner: hgsg11
       number: 1
     status:                       # 省略した値は次の既定値
       field: Status
       planning: 計画中
       ready: 実装待ち
       queued: キュー済み
       implementing: 実装中
       inReview: PRレビュー中
       done: Done
       notPlanned: 実装対象外
     failureLabel: 要対応           # 省略時 要対応
   dispatch:
     maxImplementing: 3            # 同時に開始しておくチケットの上限。省略時 3
   implement:
     model: opus                   # claude -p の --model。省略時は claude の既定
     reviewPollInterval: 3m        # PR の状態を読む間隔。省略時 3m
   ```

3. プロジェクトのルート（`paracell.yaml` と `paracell-factory.yaml` のあるディレクトリ）で worker を起動する。`gh` と Claude Code にはログインしておきます。ボードを読み書きするので、`gh` のトークンに `project` の権限を足します（`gh auth refresh -s project`）。秘密情報は設定ファイルに書きません。

   ```sh
   paracell-factory
   ```

   接続先はフラグ、環境変数、既定値の順に決まります。Ctrl-C か SIGTERM で止まります。

   | フラグ | 環境変数 | 既定値 |
   | --- | --- | --- |
   | `--address` | `TEMPORAL_ADDRESS` | `localhost:7233` |
   | `--namespace` | `TEMPORAL_NAMESPACE` | `default` |
   | `--task-queue` | `PARACELL_FACTORY_TASK_QUEUE` | `paracell-factory` |

   起動すると Schedule `paracell-enqueue` と `paracell-dispatch` がなければ作ります。

## 人が手を入れる

- 実装中のチケットに指示を送ると、動いている agent を止め、指示を足して同じセッションで再開します。

  ```sh
  temporal workflow signal --workflow-id ticket-212 --name ticket.instruct --input '"既存のヘルパーを使って"'
  ```

- 失敗は状態にせず、失敗ラベル（既定 `要対応`）と issue への 1 回のコメントで知らせます。カードは止まった列に残ります。コメントには止まった段階、paracell やスキルが返したエラー、人がすることを書きます。issue を直してラベルを外すと再試行します。ラベルを付けるのは次の 2 つだけです。
  - チケットの中身が原因でキューに登録できなかったとき（変更範囲が特定できない、宣言が既存のファイルや plan と矛盾する）。カードは「実装待ち」のままです。
  - `paracell abandon` が失敗したとき。後ろの Plan が依存していて拒否されたときも、ほかのエラーのときも、`paracell abandon` の標準エラーの内容を書きます。`paracell abandon` はリトライしません。5 分ごとに issue のラベルを読み、ラベルが外れると abandon をやり直します。
- 前提のチケットがまだキューにないときと enqueue の一時的なエラーはラベルを付けず、次の回に再試行します。
- `paracell start` が失敗したとき（前のチケットを待っているときを含む）はラベルを付けず、カードは「キュー済み」に残り、dispatch の次の回にまた試します。`paracell start` はその回の中ではリトライしません。
- `ticket-<issue>` の中のそのほかのエラー（agent の失敗、PR がない、PR が読めない、`paracell done` や `paracell dequeue` やボードの書き込みの失敗）は Temporal の activity のリトライに任せます。リトライでも失敗すると、その workflow はエラーで終わり（Failed）、ラベルもコメントも付けません。カードは止まった列に、paracell のチケットは開始したまま残り、enqueue はそれを拾い直しません。Failed の workflow を定期的に確かめ、エラーを読んで原因を直してから、`paracell done`・`paracell abandon` とボードのカードで手で終えます。

  ```sh
  temporal workflow list --query 'WorkflowType = "ticket" AND ExecutionStatus = "Failed"'
  temporal workflow show --workflow-id ticket-212
  ```
- issue を not planned で閉じると、どの段階でもカードを「実装対象外」にします。開始前（キュー済み）なら `paracell dequeue` で取り消し、実装中・PRレビュー中なら動いている agent を止めて `paracell abandon` で中止します。Cell は残すので、片付けは `paracell clean` で行います。

## `paracell factory` から移る

ファクトリーは paracell のバイナリの `paracell factory` コマンドから、別のバイナリ `paracell-factory` に移りました。`paracell factory` はなくなり、`paracell help` にも出ません。フラグと環境変数は同じです。

enqueue、dispatch、`ticket-<issue>` のコードと activity の戻り値が変わったので、動いている `ticket-<issue>` は新しい worker で replay できません（nondeterminism で失敗します）。新しい worker を起動する前に、動いている `ticket-<issue>` をなくします。

1. 古い worker（`paracell factory`）を動かしたまま、動いている `ticket-<issue>` を一覧する。

   ```sh
   temporal workflow list --query 'WorkflowType = "ticket" AND ExecutionStatus = "Running"'
   ```

2. 一覧が空になるまで古い worker で終わるのを待つ。待たない場合は、古い worker を止めてから残りを終了させる。

   ```sh
   temporal workflow terminate --query 'WorkflowType = "ticket" AND ExecutionStatus = "Running"' --reason "paracell-factory migration"
   ```

3. 終了させたチケットは人が仕上げる。新しい worker は動いている `ticket-<issue>` だけを扱うので、終了させたチケットは拾い直しません。
   - まだ開始していないもの（カードが「キュー済み」）は、`paracell dequeue <issue>` でキューから外し、カードを「実装待ち」に戻すと、enqueue がもう一度取り込みます。
   - 開始済みのもの（カードが「実装中」か「PRレビュー中」）は、PR が merged なら `paracell done <issue>`、closed なら `paracell abandon <issue>` で手で終え、カードを「Done」か「実装対象外」に動かす。
4. 古い worker を止め、`paracell-factory` を入れて、プロジェクトのルートで起動する。常駐させているなら、launchd などのジョブの `ProgramArguments` を `paracell factory` から `paracell-factory` に置き換える。`paracell-factory` は PATH の `paracell` を呼ぶので、ジョブの PATH に `paracell` を含める。

## 状態を Temporal に持っていた factory から移る

#226 で `ticket-<issue>` は状態を持たなくなり、ボードの Status 列が状態の正本になりました。workflow のコードが変わったので、動いている `ticket-<issue>` は新しい worker で replay できません（nondeterminism で失敗します）。新しい worker を起動する前に、動いている `ticket-<issue>` をなくします。手順は [`paracell factory` から移る](#paracell-factory-から移る) と同じです。namespace に残った Search Attribute `TicketStatus` は使わなくなるだけなので、消さなくてかまいません。

## #212 の factory から移る

#212 の factory からは、チケットの取り方、状態、signal、activity が変わり、動いている `ticket-<issue>` を新しい worker で続けられません（replay が nondeterminism で失敗します）。新しい worker を起動する前に次を行います。

1. 古い worker を止め、動いている `ticket-<issue>` を一覧して終了させ、[`paracell factory` から移る](#paracell-factory-から移る) の 3 のとおり人が仕上げる。`NeedsHuman` の状態と `ticket.retry`・`ticket.abandon` の signal はなくなりました。
2. `paracell-factory.yaml` を新しい形に直す。古いファイルは `field select not found` のような YAML のエラーで拒否されます。
   - `tickets.select` を消す。ボードの「実装待ち」から取ります。
   - `tickets.failedLabel` を `tickets.failureLabel` に改名する。省略すると `要対応` です。
   - `tickets.project.owner` と `tickets.project.number` を足す。Status の名前がボードと違えば `tickets.status` に書く。
3. `gh auth refresh -s project` で `gh` のトークンに `project` の権限を足し、新しい worker を起動する。

## `run.sh` と launchd から移る

1. launchd のジョブを止めて外す（`launchctl bootout gui/$(id -u)/<label>`、`~/Library/LaunchAgents/<label>.plist` を消す）。
2. `run.sh` が選んでいた issue をボードに載せて Status を「実装待ち」にし、`paracell-factory.yaml` の `tickets` にリポジトリとボードを書く。
3. `run.sh` が付けていたキュー登録済み（`paracell-queued`）や失敗（`paracell-failed`）のラベルは、factory では動いている `ticket-<issue>` と `要対応` で見分けるので外してよい。
4. Temporal サーバーを起動し、`paracell-factory` を起動する。常駐させるときは、launchd のジョブの `ProgramArguments` を `paracell-factory` に、`WorkingDirectory` をプロジェクトのルートにする。
5. `run.sh` を消す。
