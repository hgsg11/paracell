# paracell

**AI agent ごとに、issue 単位の独立した開発環境を。**

Paracell は、Template から AI agent 用の **CommanderCell** と、複数の開発対象 (**TargetCell**)・依存環境 (**DependencyCell**) を作る CLI です。CommanderCell の Workspace から TargetCell の Source をまとめて扱い、それぞれの container/network は issue ごとに分離できます。

```sh
paracell fork 123 --template feat
# --template はCell構成、--prefix はbranch prefixを独立して選択（省略時 feat）
paracell fork 123 --template fix --prefix urgent
```

この1コマンドで、issue #123 を進める CommanderCell と、その Template に定義された TargetCell / DependencyCell を起動できます。

## AI agent の並行開発を、環境ごと分離する

AI agent を並行実行すると、同じファイル、同じcontainer名、同じhost portを取り合いやすくなります。Paracell は issue ごとに CommanderCell を作り、複数の TargetCell と依存環境をまとめて扱います。

### 1 issue = 1 CellGroup

| Cell | 役割 |
| --- | --- |
| CellGroup | ID、開発チケットへの参照（`TicketID`。`fork` で作った Cell にはない）、Issue、Project、Template、通知・Source・Container driver の共通情報 |
| CommanderCell | CellGroup への参照、Workspace と `pending` / `ready`（稼働状況） |
| TargetCell | CellGroupID と、Source、Container のいずれかまたは両方を持つ開発対象 |
| DependencyCell | CellGroupID と Compose service から解決した Container 依存環境 |

CellGroup は共通情報を保持し、CommanderCell、TargetCell、DependencyCell は Group ID を共有する peer です。CommanderCell は TargetCell / DependencyCell を内包せず、TargetCell は DependencyCell を個別に参照しません。生成・削除の usecase は `CellGroupID` で同じ作業一式を特定します。Template では `commanderCell`、`targets`、`dependencies` を同階層に記述します。

Template の Workspace に Codex などの agent 起動コマンドを設定すれば、作成と同時に agent へ作業を渡せます。agent の hook から `paracell pending` / `paracell ready` を呼び、人間は TUI から CommanderCell の状態を確認できます。Claude Code の hook は `paracell init` が `.claude/settings.json` に入れるので、手で書く必要はありません（[クイックスタート](#クイックスタート)）。

### Traefikで、issueごとの通信を調査する

isolated networkを使うcellには、共有Traefik gatewayが自動で接続されます。frontendとbackendが同じcontainer portを使っていても、issueとservice aliasを含むURLで衝突せずアクセスできます。

```text
http://frontend.123.myapp.localhost
http://backend.123.myapp.localhost
```

Traefik dashboardでrouterと接続先を確認し、access logで「どのissueのURLが、どのcontainerへ流れたか」を追跡できます。Prometheus metricsとOpenTelemetry tracingも利用できます。

```sh
open http://gateway.paracell.localhost/dashboard/
docker logs -f paracell-gateway
curl http://gateway.paracell.localhost/metrics
```

Cell を使い終えたら、開発チケットをマージ済みか実装対象外にしてから、関連する TargetCell / DependencyCell の worktree、tmux workspace、container、network をまとめて片付けます。

```sh
paracell merged 123
paracell clean 123
```

### 進み具合

作業の状態は Cell ではなく、`paracell queue` が登録する開発チケットが持ちます。Cell は実行開発環境を提供するだけで、AI agent の稼働状況（`pending` / `ready`）だけを持ちます。

| ステータス | 値 | 意味 |
| --- | --- | --- |
| 実装待機 | `waiting` | キューに入り、`paracell sync` が Cell を作るのを待っている |
| 実装中 | `implementing` | Cell ができ、作っている。レビューの指摘を直しているときもここ |
| レビュー中 | `in_review` | PR を出してレビューを待っている |
| マージ済み | `merged` | PR が merge された |
| 実装対象外 | `excluded` | 取り消された、または PR が merge されずに close された |

```text
実装待機 ──→ 実装中 ⇄ レビュー中 ──→ マージ済み（戻せない）
   └────────────┴──────────┴──────→ 実装対象外（戻せない）
```

- 許す遷移は図の矢印だけです。同じステータスへの遷移や、マージ済み・実装対象外からの遷移はエラーになります。終わったチケットも消さずに残します
- `clean` できるのは、チケットがマージ済みか実装対象外の Cell と、チケットのない（`fork` で作った）Cell だけです
- `fork` で作った Cell はチケットを持たないので、`review` / `implement` / `merged` / `abandon` はエラーになります
- `providers.review` を設定しない場合、PR の作成や merge は自動では検知しません。`paracell review` / `paracell implement` / `paracell merged` / `paracell abandon` か TUI で付けます
- `providers.review: github` を設定すると、PR の作成から merge までを paracell が受け持ちます（[PR とレビュー](#pr-とレビュー)）

### PR とレビュー

`providers.review: github` のとき、Cell の Claude はコードを書いて commit するだけです。push・PR の作成・レビューを待つことは paracell が行います。merge は人が行い、PR の状態の反映とキューの後ろの開始は `paracell sync` が行います。`gh` の認証は先に済ませておいてください。

```text
Claude: 実装 → commit → paracell review --title T --body-file F（バックグラウンドで実行してターンを終える）
paracell: push → PR を作成 → Review を保存 → in_review → 次のイベントまで待つ
   ├─ 新しいレビュー・コメント → PR ごとの target・URL・worktree・件数と、いつ以降が新しいかを出して終了 → Claude が起こされる
   │     Claude: paracell implement → 直す → commit → paracell review（2 回目以降は引数なし）
   ├─ 全部の PR に Approve が付き Request changes が残っていない → merge せず「人の merge 待ち」を返して終了
   ├─ 全部の PR が merge された → チケットを merged にする → Plan と Review を外す → 終了
   └─ 全部の PR が close された → チケットを excluded にする → 同上（後ろの Plan が依存していれば変えずに人の判断を待つ）
（キューの後ろの開始は、次の paracell sync が行う）
```

- 1 回目の `paracell review` は `--title` と `--body-file` が必要です。変更（base にない commit）のある target ごとに PR を作り、本文の末尾に `Closes #<issue>` を付けます。2 回目以降は引数なしで、push して待ちます（引数を渡すとエラー）
- 未 commit の変更があるとエラーになります。変更のある target が 1 つもなくてもエラーです
- 待っている間 Claude は動かず、トークンを使いません。paracell は 45 秒ごとに GitHub に問い合わせます。待つ時間に上限はありません
- 起こすときのメッセージには、新しいイベントがあった PR ごとに target 名、PR の URL（provider が返さなければ `PR #<番号>`）、worktree のパス（相対なら `$PARACELL_ROOT/<path>`）、件数と verdict の内訳を出し、先頭に「どの時刻より後のものか」（初回は「すべて」）を出します。本文は paracell では取得しません。Claude はその worktree で `gh pr view <URL> --comments`（会話とレビュー本文）と `gh api repos/{owner}/{repo}/pulls/{number}/comments`（行コメント）を読み、示された時刻より後のものに対応します
- 届けたレビュー・コメントは二度届けません。Claude が直している間に来たものは、次の `paracell review` ですぐ返ります
- Claude は PR にコメントを書きません（自分のコメントで自分を起こしてしまうため）。対応内容は commit メッセージに書きます
- merge は人が判断して行います。待っている `paracell review` は、全部の PR が Approve されても merge しません。`paracell merge <cell>`（`--squash` / `--rebase` も可。既定は merge commit）は、まだ merge されていない PR だけを merge し、全部が merge 済みになったらチケットを `merged` にして Plan と Review を外します。何度実行しても結果は同じです。merge が失敗したら（必須のチェックが落ちているなど）エラーを返し、何も変えません
- GitHub の画面で merge・close した場合は、待っている `paracell review` か、次の `paracell sync` が検知してチケットを `merged` / `excluded` にします
- 一部の PR が merge され、残りが close された場合は自動では決めません。`paracell ls` と TUI に警告が出るので、`paracell merged <cell>` か `paracell abandon <cell>` を選んでください。どちらでも Review は消えます
- `paracell ls` は `PR` 列にレビュー中の PR 番号を出します

### キュー: 同じファイルを触る Cell を順番に動かす

並べて動かす Cell どうしが同じファイルを変えると、あとで git のコンフリクトになります。`paracell queue` は、`.paracell/plans/<issue>.paths` に宣言した変更予定のファイルを読み、開発チケット（実装待機）、そのチケットの Plan（変更予定のパスと順番）、Queue entry（Cell を作るときの template・prefix・command）を一度に登録します。どれかが弾かれたら何も残しません。Cell を作る（fork する）のは `paracell sync` だけで、前にある Plan とぶつからないチケットの Cell を作り、ぶつかるチケットは先行するチケットがマージ済み・実装対象外になって Plan が外れるまで待たせます。

宣言ファイルは 1 行に 1 パスで、種類（`modify` / `create`）とパスを空白で区切って書きます。空行と `#` で始まる行は無視します。

```text
# .paracell/plans/201.paths（既存のファイルを変える。削除も modify）
modify internal/app/cli.go

# .paracell/plans/202.paths（新しいファイルも作る）
modify internal/app/cli.go
create internal/app/queue.go
```

```sh
paracell queue 201 --title "CLI の出力を直す" --template self
# => ready 201 (paracell sync starts it)
# 201 と internal/app/cli.go が重なるので待つ
paracell queue 202 --title "queue コマンドを足す" --template self
# => waiting 202 for 201
paracell sync                   # 201 の Cell を作り、チケットを実装中にし、Queue entry を消す
paracell planned internal/      # 未完了のチケットの Plan が宣言しているパスを引く
paracell merged 201             # 201 をマージ済みにし、Plan を外す（GitHub で merge したなら sync が反映する）
paracell sync                   # マージ済みの 201 を clean し、202 を開始する
```

| ルール | 内容 |
| --- | --- |
| 宣言 | ワークスペースの `.paracell/plans/<issue>.paths` に、`modify <path>`（既存のファイル。削除もここ）と `create <path>`（新しいファイル）を 1 行に 1 つずつ、1 つ以上書く。ファイルがない・宣言が 1 つもない・種類が `modify` / `create` 以外・パスがない行があるとエラー（行番号つき）で、何も登録しない。paracell はこのファイルを読むだけで、作成も削除もしない。パスはワークスペース（`paracell.yaml` のあるディレクトリ）からの相対パスで、ファイルだけ。絶対パス・`..`・末尾 `/`・glob はエラー。rename は扱わない |
| タイトル | `--title` は必須。空白を詰めて空でなく、制御文字や書式文字（ESC や bidi の上書きなど）を含まなければよく、長さの上限はない。`ls`・`planned`・TUI のラベルになり、長いものは省略して表示する |
| 衝突 | 宣言したパスが 1 つでも重なれば衝突。後から入ったチケットが、先に入った未完了のチケットの後ろに並ぶ |
| modify の検証 | ディスクにある、または前の Plan が create と宣言している。どちらでもなければエラー |
| create の検証 | ディスクにも、ほかの Plan の create にもない。あればエラー |
| 検証のタイミング | キューに入れる時だけ。違反はまとめて 1 つのエラーで返す。存在しない template・prefix、空のタイトル、同じ issue の終わっていないチケットや Cell もここでエラーになる |
| 開始 | `paracell sync` が、前にぶつかる Plan が残っていない実装待機のチケットを入れた順に開始する。Queue entry の設定で Cell を作り、チケットを実装中にし、Queue entry を消す。先行するチケットを `merged` / `abandon`（TUI の `m` `m` / `a` `a` も）にするとその Plan が外れ、次の `sync` で後ろが開始される |
| 取り消し | 実装待機のチケットは `paracell dequeue <issue>` で実装対象外にできる。実装中・レビュー中のチケットは `merged` / `abandon` で終える。自分の create したファイルを後ろの Plan が modify していると、`dequeue` / `abandon` は拒否して依存している issue を表示する（`merged` は外せる。作ったファイルはディスクにあるため） |
| 対象外 | `fork` で直接作った Cell はチケットを持たず、キューの判定に入らない。`fork` の動きは変わらない |

- 開始の fork が途中で失敗した Cell は `failed` で残り、チケットは実装中のまま後ろを待たせます。`paracell abandon` してから入れ直してください。Cell を作る前に失敗したチケットは実装待機のまま残り、次の `sync` がやり直します
- 宣言を直すときは宣言ファイルを直し、`dequeue` して入れ直します
- `paracell ls` と TUI は、待ちのチケットのタイトルと待っている相手も表示します
- 既存の `.paracell/state.db` は移行しません。作り直してください

#### `paracell sync`

`paracell sync` は、キューのチケットを開始する（fork する）唯一のコマンドです。手元で使うときは、`queue` の後や PR を merge・close した後に人が実行してください（常駐させて定期実行する使い方も想定しています）。

1. `providers.review` があれば、Review のあるチケットごとに PR の状態を取得する
   - 全部の PR が merge 済み → チケットを `merged` にし、Plan と Review を外す。全部が merge されずに close → チケットを `excluded` にし、Plan と Review を外す。ただし後ろの Plan が自分の create したファイルを modify していれば変えず、人の判断待ちとして出力する
   - open が残る・Approve 済み・merge と close の混在 → 何もしない（混在は人の判断待ちとして出力する）
2. チケットが `merged` の Cell をすべて clean する（`paracell clean` と同じ処理）。この sync で `merged` にしたチケットだけでなく、`paracell review` の待機・`merge`・`merged` で `merged` になったチケットの Cell も片付ける。`excluded` のチケットの Cell は push していない作業が残っていることがあるので残す。人が確認して `paracell clean` してください
3. 前にぶつかる Plan のない実装待機のチケットを、入れた順に開始する（Cell を作り、実装中にし、Queue entry を消す）
4. 結果を 1 行ずつ出す: `merged <cell>`、`excluded <cell>`、`undecided <cell>: ...`、`cleaned <cell>`、`clean failed <cell>: <理由>`、`started <issue>`、`failed <issue>: <理由>`（何もなければ `nothing to sync`）

- `sync` は merge しません
- 何度実行しても同じ結果になります。先に `paracell review` の待機や `merged` / `abandon` が終えたチケットの PR の状態は取得し直しません（`merged` のチケットの Cell は手順 2 で clean します）
- 1 つの Cell の PR が取得できなくても、ほかの Cell とチケットの開始は続け、失敗は出力とエラーで報告します
- 1 つの Cell の clean が失敗しても、ほかの Cell の clean とチケットの開始は続け、失敗は出力とエラーで報告します。その Cell は状態に残るので、次の `sync` がやり直します
- clean するのは `sync` だけです。`paracell review` の待機・`merge`・`merged` は clean しません

> **アップデート時の注意**: 以前の版は進み具合の代わりに `done`（true / false）を保存していました。古い記録は変換しないため、アップデート前に既存の Cell を `paracell clean` で片付けてください。

## インストール

```sh
brew install --cask hgsg11/homebrew-paracell/paracell
```

Nix を使う場合:

```sh
nix run github:hgsg11/paracell
# または
nix profile install github:hgsg11/paracell
```

Nix package には実行時依存として `git` と `tmux` が含まれます。

または:

```sh
go build -o paracell ./cmd/paracell
```

### Claude Code プラグイン

Cell へのディスパッチ（`paracell` skill）、承認済み issue の無人 queue（`paracell-queue` skill）、Cell の中での実装（`paracell-implement` skill）を Claude Code のプラグインとして配布しています。

```sh
claude plugin marketplace add hgsg11/paracell
claude plugin install paracell@paracell
```

skill は `/paracell:paracell`、`/paracell:paracell-queue`、`/paracell:paracell-implement` として使えます。対象リポジトリに `.claude/ticket-to-pr/` があり [ticket-to-pr-lite](https://github.com/hgsg11/plugin-aidlc-ref-dev)（0.3.0 以降、`delivery: commit`）が入っていれば、`paracell-implement` は Cell の中の実装と検証をそれに任せます。更新は `claude plugin update paracell@paracell` で取り込めます。GitHub の SSH 鍵がない環境では `CLAUDE_CODE_PLUGIN_PREFER_HTTPS=1` を設定してください。

## クイックスタート

```sh
paracell init
paracell fork 123 --template self
paracell
```

`paracell init` は `paracell.yaml` と `.paracell/state.db` を用意します。既存の設定は上書きしません。生成される template は、このリポジトリ自身を worktree として 1 つ複製する `self` だけで、CommanderCell の `agent` window は `claude "{{.Command}}"` で起動します。`paracell fork 123 --template self --command "..."` で、`claude` に初期命令を渡して開始できます。template を編集して、作りたい cell の形を決めます。

`paracell init` は、`paracell.yaml` があるかどうかに関係なく、`paracell.yaml` と同じディレクトリの `.claude/settings.json` に Claude Code の hook を 2 つ入れます。Cell の中の Claude が発言を受けて作業を始めると `pending`、応答を終えると `ready` になります。

| Claude Code のイベント | 実行するコマンド |
| --- | --- |
| `UserPromptSubmit` | `[ -z "$PARACELL_CELL" ] \|\| paracell pending` |
| `Stop` | `[ -z "$PARACELL_CELL" ] \|\| paracell ready` |

- 既存の `.claude/settings.json` の内容（`permissions`、`env`、他の hook など）とキーの順序は残し、hook をイベントの配列の末尾に足します。書き直すときはインデントが 2 スペースにそろいます
- 同じコマンドの hook がすでにあれば足しません。何度 `paracell init` を実行しても hook は 1 つずつで、2 回目以降はファイルを書き直しません
- JSON として読めない、または `hooks` やイベントの値の型が想定と違うときは、ファイルを変えずにエラーで終わります
- Cell の外（`PARACELL_CELL` が空）で Claude Code を使っても、hook は何もせずに正常終了します

branch prefix の既定値は `feat: feat/`、`update: update/`、`fix: fix/` です。`prefixes` を書いていない project にも適用され、`paracell.yaml` に書いた prefix は既定値より優先されます。`fork` で `--prefix` を省略すると `feat` を使います。

`fork` が source、files、containers、workspace の途中で失敗した場合、CommanderCell は `failed` として残ります。

```yaml
project:
  name: ""
providers:
  source: git
  workspace: tmux
  notifications: tmux
templates:
  feat:
    commanderCell:
      name: workspace
      workspace:
        windows:
          - name: agent
            command: 'codex "{{.Command}}"'
    targets:
      repository:
        source:
          base: main
          branchMode: create
```

各templateは自分の定義だけで内容が決まります。他のtemplateからの継承はありません。

`commanderCell`、`targets`、`dependencies` はtemplateごとに定義します。ターゲットと依存セルは CommanderCell の子ではなく、同階層に定義します。DependencyCell は Compose service 名だけを列挙し、Container 設定を持ちません。

`extends` または `abstract` を含む設定は、削除されたフィールドとして読込時にエラーになります。親の定義を各templateに直接書いて移行してください。template変数は、選択したtemplateの `issue`、`name`、`project`、`Command` で展開されます。

### ワークスペースと Cell のディレクトリ

`paracell.yaml` があるディレクトリを **ワークスペース** と呼びます。Cell のディレクトリ `.paracell/cells/<cell>/` は、ワークスペースと同じ相対パス構造の写しです。target の worktree は `.paracell/cells/<cell>/<source.path>` に作られ、ワークスペースからの相対パスが Cell の中でもそのまま通じます。

```text
ws/                          .paracell/cells/<cell>/
  paracell.yaml
  .claude/            コピー →   .claude/
  frontend/  (repo)   worktree→  frontend/
  backend/   (repo)   worktree→  backend/
```

- `source.path: .`（`paracell.yaml` がリポジトリの中にある構成）では、Cell のディレクトリそのものが worktree になります
- 同じ `source.path` を持つ target は 1 つの worktree を共有します（cell の branch は 1 つのため）。target 名はディレクトリのパスに使いません
- `source.path` は git リポジトリのトップレベルを指す必要があります。サブディレクトリを指すと source の工程で失敗します
- `source.path` が入れ子になる場合（`.` と `services/api` が別リポジトリなど）は、浅いパスから順に worktree を作り、`clean` では深いパスから順に消します

ワークスペースのファイルを Cell にコピーするには、最上位の `workspace.copy` にワークスペースからの相対パスを書きます。ファイルとディレクトリのどちらも書け、全 template 共通です。

```yaml
workspace:
  copy:
    - .claude/
    - .env.local
templates:
  ...
```

- 既定でコピーするものはなく、書いたものだけをコピーします
- 絶対パス、ワークスペースの外を指すパス（`..`）、`workspace` の未知のキーは設定の読み込みでエラーになります
- コピーは source の工程で、すべての worktree を作った後に行います。symlink ではなく実体をコピーし、git で追跡されているファイルも含めて、コピー先に同じパスがあれば上書きします
- 書いたパスがワークスペースに存在しなければ source の工程で失敗し、Cell は `failed` として残ります
- source を持つ target がない template は Cell のディレクトリを作らないので、コピーもしません
- `clean` はすべての worktree を消せた後に、コピーしたファイルを含む Cell のディレクトリごと削除します。worktree の削除に失敗したときは Cell のディレクトリを残します

> **アップデート時の注意**: 以前の版は worktree を `.paracell/cells/<cell>/<target>/source` に作っていました。古い配置で作った Cell には対応しないため、アップデート前に既存の Cell を `paracell clean` で片付けてください。

## Container gateway

Docker provider でcontainerを使うCommanderCellには専用networkが作られます。paracell は共有の `paracell-gateway` container（Traefik）を用意し、host の `127.0.0.1:80` だけに公開します。gateway は各CommanderCell専用networkへ接続され、公開済みTCP container portを使ってrouteを自動生成します。networkやgateway用の追加設定は必要ありません。

Traefik dashboard はデフォルトで有効になり、次の URL から利用できます。末尾の `/` は必須です。dashboard と API は専用の管理 port や `api.insecure` を使わず、既存の loopback-only web entrypoint を通じて `gateway.paracell.localhost` にだけ route されます。

```text
http://gateway.paracell.localhost/dashboard/
```

access log、tracing、Prometheus metrics もデフォルトで有効です。metrics は別portを公開せず、同じhostの `http://gateway.paracell.localhost/metrics` から取得できます。

通信を調査するときは、用途に応じて次を使います。

```sh
# router、service、middleware、設定errorを確認する
open http://gateway.paracell.localhost/dashboard/

# requestのHost、path、status、接続先、処理時間を追う
docker logs -f paracell-gateway

# Prometheus形式の現在値を取得する
curl http://gateway.paracell.localhost/metrics
```

dashboardはrouting設定を確認する画面で、access logや時系列graphの保存先ではありません。metricsの履歴とgraphが必要ならPrometheus / Grafana、traceの検索画面が必要ならOpenTelemetry CollectorとJaeger / Tempoなどを接続してください。

公開 port が 1 個の container は、すべての HTTP path と WebSocket を次の URL で利用できます。

```text
http://<service-role>.<cell>.<project>.localhost
```

公開 port が複数ある場合は、container port ごとに prefix が付きます。

```text
http://p<containerPort>.<service-role>.<cell>.<project>.localhost
```

たとえば project `myapp` の cell `123` で service role `frontend` が container port `3000` と `8080` を公開していれば、`http://p3000.frontend.123.myapp.localhost` と `http://p8080.frontend.123.myapp.localhost` を使います。source container名、Composeが生成したalias、追加のnetwork aliasはURLになりません。route の upstream はcell固有のcopied containerとinternal portです。そのため、複数cellが同じservice roleを持っていても衝突しません。公開TCP portがないcontainerにはrouteを作りません。

source network aliasは、copied containerから`http://backend`のようにcontainer間通信するため、cell専用networkへ引き続きコピーされます。さらにcopied containerにはservice role自身もnetwork aliasとして必ず追加されます。これらの内部通信用aliasと、外部公開するcanonical URLは別のものです。

database serviceに`database.mode: shared`を指定すると、database containerだけは複製せず、source database containerをcell専用networkへ接続します。source databaseが既存networkで持つaliasをすべてコピーし、固定の`db` aliasやservice role aliasは追加しません。利用可能なaliasがない場合はcell作成を中止します。同じsource databaseを複数cellへ接続でき、rollbackと`paracell clean`は対象cellのnetwork接続だけを切断します。

Paracellが作成するDocker resource名は、networkが`paracell-<project>-<cell>`、copied containerが`paracell-<project>-<cell>-<service-role>`です。ユーザーが起動したsource containerの名前は変更せず、このmanaged resource命名の対象にもなりません。project名自体が`paracell`なら`paracell-paracell-...`となりますが、先頭の`paracell`は管理namespace、2つ目はproject名であり、重複を省略しません。既存cellのresourceやURLは自動renameされず、修正版でcellを再作成した時点からこの規則が適用されます。

`paracell clean` は copied container の削除によって route を解除し、shared databaseとgatewayを対象cell networkから切断してからnetworkを削除します。gateway自体とshared databaseの元network接続は残ります。

初回起動時には Docker が `traefik:v3.7` image を利用できる必要があります。まず `127.0.0.1:80` を使い、port 80 が別 process/container に使われていれば loopback 上の空き port を Docker に自動割当させます。fallback 先は `docker port paracell-gateway 80/tcp` で確認でき、その場合は表示された port を URL へ付けてください。たとえば fallback port が `49152` なら dashboard は `http://gateway.paracell.localhost:49152/dashboard/` です。gateway は route 検出のため `/var/run/docker.sock` を read-only mount しますが、Docker API socket 自体が強い権限を持つ点には注意してください。

## TUI

```text
  CELL          TEMPLATE  PROGRESS STATUS
> CLI の出力…   feat      impl
  456           fix       review   ..

  go root
```

- `j` / `k`: 移動
- `tab`: cell 一覧と template 一覧のフォーカス切り替え
- `l`: cell に入る
- `m` `m`: チケットをマージ済みにする（戻せないので 2 回押して確認する）。レビュー中の PR がある Cell では `paracell merge` と同じく PR を merge する
- `a` `a`: チケットを実装対象外にする（戻せないので 2 回押して確認する）
- `d` `d`: clean
- template 一覧で `y` `y`: issue 番号入力モード
- issue 番号入力後 `enter`: fork
- `q`: 閉じる

ラベルはチケットのタイトル（長いものは省略する。チケットのない Cell は Cell 名）、進み具合はチケットのステータスで、`impl`（実装中）、`review`（レビュー中）、`merged`（マージ済み）、`exclude`（実装対象外）と表示します。マージ済み・実装対象外のチケットの Cell で `m` や `a` を押すとエラーを表示します。`m` `m` / `a` `a` は `paracell merged` / `paracell abandon` と同じく、チケットの Plan を外します（待ちのチケットは次の `paracell sync` が開始します）。

レビュー中の Cell は行の末尾に PR 番号（`#180`）を表示します。PR の一部が merge、残りが close された Cell は `!#180,#181` と表示し、選ぶと `paracell merged` か `paracell abandon` を選ぶよう案内します。

キューで待っているチケットは、cell 一覧の下に `<タイトル>  wait <待っている相手>` と表示します（選択はできません）。

TUI から実行した Git、Docker、tmux などの標準出力・標準エラーと Paracell 自身のエラーは、画面下部の共通ログ領域へリアルタイム表示されます。長い行と複数行のエラーは画面幅で折り返され、表示は常に最新行へ追従します。

TUI と単独 CLI のどちらから実行しても、コマンドの開始・成功・失敗、Paracell の標準出力、および外部処理の標準出力・標準エラーは、project ごとの `.paracell/logs/paracell-YYYYMMDD.log` に `時刻 レベル [処理元] 内容` のプレーンテキスト形式で保存されます。単独 CLI の標準出力・標準エラーは従来どおり端末にも表示されます。

ログは日付単位でファイルを分け、複数の CLI/TUI プロセスから同じ日のファイルへ追記できます。過去の日次ログは自動削除しません。`.paracell/` は Git 管理外です。

tmux の中で `paracell pending` / `paracell ready` を実行すると、現在の cell の `STATUS` が変わります。`view` は自動で state を読み直します。

`paracell ready` は `Ready: {{.name}}` を通知します。`providers.notifications: tmux` は対象 cell の tmux session に接続している各 client のステータスラインへ `tmux display-message` で表示します。対象 cell の client に加えて、root session（`<project>-root`、default server）に接続している client にも同じメッセージを表示します（root session がなければ無視します）。それ以外の session の client には通知しません。desktop 通知やベル音は出しません。`none` または省略で通知を無効にできます。

macOS のデスクトップ通知には、次のように設定します。

```yaml
providers:
  source: git
  workspace: tmux
  notifications: terminal-notifier
```

`terminal-notifier` が同じ Ready メッセージを表示します。Homebrew Cask で Paracell をインストールすると、依存 Formula として `terminal-notifier` も導入されます。実行に失敗した場合は `paracell ready` が通知エラーを返します。この Provider は macOS 専用で、Linux のネイティブ通知や通知クリックから Cell / Workspace へ移動する操作には対応していません。

`paracell` を引数なしで実行すると、project ごとの root tmux session に入ります。そこで `C-p` を押すと `paracell view` を popup で開けます。

paracell が作成した tmux session の中では、`C-p` で `paracell view` を popup で開けます。popup から `l` を押すと、選択した cell の tmux session に切り替わります。

paracell の root / cell tmux session ではマウス操作が有効です。ドラッグした文字列は tmux のバッファにコピーされ、OSC 52 対応の terminal では system clipboard にも反映されます。ホイールで copy mode に入り、履歴をスクロールできます。

tmux session 名は、root が `<project>-root`、cell が `<project>-<issue>` です。

root session は通常の（default）tmux server に作られ、`tmux ls` などの一覧に表示されます。cell session は project ごとの専用 tmux server（`tmux -L paracell-<project>`）に作られるため、通常の `tmux ls`、`prefix+s`、choose-tree には表示されません。cell の一覧は `tmux -L paracell-<project> ls` で確認できます。server をまたぐ移動（root → cell、cell → root）は、`detach-client -E` で同じ端末の client を付け替えるため tmux が入れ子になりません。cell → cell は従来どおり `switch-client` です。この変更より前に default server に作られた cell は、専用 server に見つからない場合に default server を探して、enter・clean・ready 通知の対象にします（自動では移し替えません）。

paracell が管理する tmux session では、ターミナルのタブタイトルを `<project>` に固定します。ステータスラインの左側は、root session が `root`、cell session が `<issue>` です。window 表示は root / cell session ともに window name のみです。cell session では左側の label に続けて `<issue> window1 window2` と並び、各 window に label を繰り返しません。window name が現在の label（issue 番号）と `:` で始まる場合は、連続した重複 prefix をすべて除きます（例: `123:123:window1` は `window1`）。current / non-current window と起動後に追加した window に同じ形式を適用し、window flags は維持します。右側は tmux の既存表示を保ちながら時刻と日付を追加します。それ以外のステータスライン設定は tmux の現在の設定を引き継ぎます。

### PC 再起動後に tmux session を復元する

[tmux-resurrect](https://github.com/tmux-plugins/tmux-resurrect) と [tmux-continuum](https://github.com/tmux-plugins/tmux-continuum) を使う場合は、たとえば TPM の設定を次のようにします。continuum は自動保存用の処理を `status-right` に追加するため、plugin 一覧の最後に置いてください。paracell は既存の `status-right` を残したまま時刻と日付を追加します。

```tmux
set -g @plugin 'tmux-plugins/tmux-resurrect'

# Codex が動いていた pane は、保存時のコマンドをそのまま再実行せず
# その作業ディレクトリで最後の会話を再開する。
set -g @resurrect-processes '"~codex->codex resume --last"'

set -g @continuum-restore 'on'
set -g @plugin 'tmux-plugins/tmux-continuum'

# TPM の初期化は plugin 設定より後に置く。
run '~/.tmux/plugins/tpm/tpm'
```

continuum が tmux server 起動時に通常の resurrect 復元を行います。復元後は従来どおり `paracell` から root session に入り、TUI から cell に入ってください。その際、resurrect が保存対象にしない `PARACELL_ROOT` / `PARACELL_CELL`、paracell key table、new-window hook、復元済み全 window の label を再設定します。復元時点ですでに起動済みの shell は後から session 環境変数を継承できないため、`pending` / `ready` は `PARACELL_CELL` / `PARACELL_ROOT` がなくても `.paracell/cells/<cell>/` 以下の作業ディレクトリから cell とプロジェクトのルートを判定します。

これらの plugin や設定がない場合、paracell の session 作成・接続動作は従来どおりです。独自の保存・復元コマンドは追加していません。

`C-p` の popup は幅65列、高さ24行の固定サイズで画面中央に表示され、tmux の `display-popup` 対応版を前提にしています。

## コマンド

```text
paracell init
paracell fork <issue> --template <template> [--prefix <prefix>] [--command <command>]
paracell queue <issue> --title <title> --template <template> [--prefix <prefix>] [--command <command>]
paracell planned [prefix]
paracell dequeue <issue>
paracell sync
paracell view
paracell ls
paracell clean <cell> [--force]
paracell pending
paracell ready
paracell review [--title <title> --body-file <file>]
paracell implement
paracell merge <cell> [--squash|--rebase]
paracell merged <cell>
paracell abandon <cell>
paracell exit
paracell version
paracell --version
```

- `init`: `paracell.yaml`（なければ）と `.paracell/state.db` を用意し、`.claude/settings.json` に Claude Code の `pending` / `ready` hook と、Cell の Claude が確認なしで実行できるよう `permissions.allow` の `Bash(paracell review:*)` / `Bash(paracell implement:*)` を入れる（既存の内容は残し、あれば足さない）
- `fork`: issue 用の cell を作る。`--command` で template に渡す初期命令を指定できる。option の順序は任意。開発チケットは作らない
- `queue`: `.paracell/plans/<issue>.paths` に宣言した変更予定のファイルを読み、開発チケット（実装待機）・Plan・Queue entry を一度に登録する（開始はしない）。`--title` に issue のタイトルを渡す（必須）。ぶつからなければすぐ開始できると出し（`ready <issue> (paracell sync starts it)`）、ぶつかれば待つ相手を出す（`waiting <issue> for <issue>, ...`）。そのほかの option は fork と同じ。宣言はコマンドの引数では渡せず、宣言ファイルからだけ読む
- `planned`: 未完了のチケットの Plan が宣言しているパスを `KIND`・`PATH`・`ISSUE`・`TITLE` で一覧する。`prefix` を渡すとパスの前方一致で絞り込む
- `dequeue`: 実装待機のチケットを実装対象外にし、Plan と Queue entry を外す。実装中・レビュー中のチケットや、後ろの Plan が依存しているチケットにはエラーになる（依存している issue を表示する）
- `sync`: PR の状態をチケットのステータスに反映し、マージ済みのチケットの Cell を clean して、ブロッカーのない実装待機のチケットを開始する。実装対象外のチケットの Cell は残すので、人が確認して `paracell clean` する（[`paracell sync`](#paracell-sync)）。キューのチケットを開始するのはこのコマンドだけ
- `view`: TUI で cell を操作する
- `ls`: cell一覧（ラベルはチケットのタイトルで、長いものは省略する。チケットのない cell は cell 名）と作成状態、work status、進み具合（`PROGRESS`。チケットのステータス）、レビュー中の PR 番号（`PR`）を出す。PR の一部が merge、残りが close された cell には警告を出す。failed cellでは失敗工程と直近errorも1行で表示する。キューで待っているチケットがあれば、続けて `WAITING`・`TITLE`・`BLOCKED_BY` の表を出す
- `clean`: cell の worktree / Cell のディレクトリ（コピーしたファイルを含む）/ container / session を片付ける。チケットがマージ済みか実装対象外の cell と、チケットのない cell だけを片付けられる。チケットは残す
- `pending` / `ready`: `PARACELL_CELL` の status を変える
- `review` / `implement`: `PARACELL_CELL` のチケットを、実装中からレビュー中に、レビュー中から実装中に変える。`providers.review: github` なら `review` は push・PR の作成・レビュー待ちまで行う（[PR とレビュー](#pr-とレビュー)）
- `merge`: 指定した cell のまだ merge されていない PR を merge し、チケットをマージ済みにする。Cell の外から使う
- `merged` / `abandon`: 指定した cell のチケットをマージ済み / 実装対象外にする（PR は merge しない）。同じトランザクションで Plan と Review を外す（待ちが解けたチケットは次の `sync` が開始する）。Cell の外からも使える。戻せない。`abandon` は、後ろの Plan が依存していると拒否して依存している issue を表示する
- `exit`: tmux client を detach し、`paracell` を実行した元のシェルとディレクトリに戻る

チケットのタイトルは表示専用で、cell の指定には CommanderCell ID、CellGroup ID、Issue、Name を使います。

## 設定メモ

- `targets.<name>.source.base`: cell branch を新規作成するときの作成元。書かれたとおり `git worktree add` に渡すため、`main` はローカルの `main`、`origin/main` は fetch 直後の `origin/main` から作る。省略または `current` なら現在の `HEAD` から作る
- source を作る前に、repository に `origin` remote があれば `git fetch origin` を実行する。`origin` がなければ fetch せず、fetch が失敗すると source の工程で cell 作成が失敗する
- cell branch（`<prefix><ticket-id>`）はローカルに既存 branch があればそれを使い（pull や rebase はしない）、ローカルになく `origin/<branch>` があればそれを追跡する branch を作り、どちらにもなければ `base` から新規作成する
- 既存 branch が手元の作業ディレクトリや別の cell でチェックアウト中だと source の工程で失敗し、`paracell ls` にエラーが出る。`paracell clean` は worktree だけを消し、branch は残す
- `workspace.copy`: ワークスペースから Cell のディレクトリへコピーするパス（[ワークスペースと Cell のディレクトリ](#ワークスペースと-cell-のディレクトリ)）
- `containers.<container>.files`: container に mount するファイル。source は target の worktree（`.paracell/cells/<cell>/<source.path>`）からの相対パス
- source container の bind mount のうちプロジェクトのルート内を指すものは、Cell のディレクトリの同じ相対パス（`.paracell/cells/<cell>/<プロジェクトのルートからの相対パス>`）に置き換える
- container serviceを持つcellには、cell専用Docker networkと自動HTTP gateway routeを常に作る
- `containers.services.<service>.environment`: service ごとの環境変数を設定する。source container の環境変数をコピーした後、同名の変数をこの設定で上書きする
- `volumeMode: copy`: named volume を複製する
- `volumeMode: readonly`: 共有 volume を read-only で使う
- `database.mode: copy`: cell専用database containerとvolumeを作り、schemaをコピーする。省略時も後方互換のため`copy`
- `database.mode: shared`: source database containerをcell専用networkへ既存alias付きで接続する。`volumeMode`、`copyMode`、`initFiles`との併用は不可
- copy modeは`volumeMode: copy`、`database.system: mysql`、`database.copyMode: schema`の組み合わせだけをサポートする
- `database.copyMode: schema`: system database を除く全 DB の schema を cell に用意する
- `database.copyMode: data`: 設定読み込み時に未実装エラーとして拒否する
- `providers.notifications: tmux`: `paracell ready` 後に tmux message を出す
- `providers.notifications: terminal-notifier`: macOS デスクトップに Ready 通知を出す
- `providers.notifications: none` または省略: 通知なし
- `providers.review: github`: PR の作成・レビュー待ち・`paracell merge` を `gh` で行い、`paracell sync` が PR の状態を反映する
- `providers.review: none` または省略: `paracell review` はレビュー中にするだけ。PR は Claude か人が作り、merge 済みは人が付ける
tmux command では `{{.issue}}`、`{{.name}}`、`{{.Command}}` を使えます。`{{.Command}}` は `fork --command` で指定した初期命令へ展開されます。TUI から fork した場合は空文字列です。

TargetCell の `containers` には複数の Compose service を列挙できます。同じ CellGroup 内で同じ service と同じ mount path を使う Container は CellGroup 専用のコピー Volume を共有し、別 CellGroup とは共有しません。共有する Volume のコピーは cell 作成時に 1 回だけ行います。

target 名と container 名は YAML のキーとして一意であればよく、複数の target に同じ container を書いて、それぞれ別の `environment` と `files` を指定できます。Paracell が Docker の名前に変換した後に同じになる名前（大文字・小文字・空白・記号だけが違う名前や、`a-b`/`c` と `a`/`b-c` のようにつなげると同じになる組）は、ぶつかる名前にだけ元の名前から作った 8 桁のハッシュを付けて区別します。ぶつからない名前は今までと同じです。gateway の URL の service role も、複数の container で同じになるときだけ `<service-role>.<target>` にします（例: `http://app.api.123.myapp.localhost`）。network alias にはプレフィックスもハッシュも付けません。同じ `source.path` を持つ target は 1 つの worktree を共有し、symlink は作りません。target 名はコンテナ名と gateway の service role にだけ使い、ディレクトリのパスには使いません。`files` に書いたパスは、source container の同じパスの mount より優先します。この規則より前の版で、名前がぶつかる target を持つ cell（例: `API` と `api`）を作っていた場合、`paracell clean` はハッシュ付きの名前で削除するため、古いコンテナは手で削除してください。DependencyCell は service 名だけを `dependencies` に列挙し、既存の Compose service Container を CellGroup 専用 network に接続します。

container service の環境変数では `{{.issue}}`、`{{.name}}`、`{{.project}}` を使えます。`environment` にない変数は source container の値をそのまま引き継ぎ、空文字列を指定した変数は明示的に空へ上書きします。environmentはcell専用network上のapplication containerに適用され、共有gatewayの設定とrouteはそのまま維持されます。

```yaml
prefixes:
  feat: feature/
  fix: fix/
  urgent: urgent/
templates:
  feat:
    commanderCell:
      name: workspace
      workspace:
        windows:
          - name: agent
            command: 'codex "{{.Command}}"'
    targets:
      web:
        source:
          path: web
          base: origin/main
        containers:
          app:
            environment:
              PARACELL_ISSUE: "{{.issue}}"
              PARACELL_CELL: "{{.name}}"
              PARACELL_PROJECT: "{{.project}}"
              OPTIONAL_VALUE: ""
          worker: {}
    dependencies: [database]
```

### Target を持たない template

要件定義のように、コードを読んで issue やドキュメントを書くだけの作業では、`targets` を書かず `commanderCell` だけの template を使えます。

```yaml
templates:
  requirements:
    commanderCell:
      name: workspace
      workspace:
        windows:
          - name: claude
            command: claude "{{.Command}}"
```

- `paracell fork <ticket-id> --template requirements` で作れます。worktree・branch・container・Cell のディレクトリは作られず、tmux のセッションだけができ、window はプロジェクトのルート（`paracell.yaml` のある場所）で起動します。
- source を持つ Target がない template（containers だけを持つ Target しかない template を含む）も、同じくプロジェクトのルートで起動します。
- pending / ready、TUI での表示、`clean` は他の Cell と同じように使えます。
- 注意: プロジェクトのルートは他の Cell や手元の作業と共有されます。この種類の Cell でファイルを編集すると、互いに上書きしてしまうことがあります。

## ファイル

- `paracell.yaml`: 設定と template
- `.claude/settings.json`: `paracell init` が Claude Code の `pending` / `ready` hook を足す Claude Code の設定
- `.paracell/state.db`: cell の状態を保存するSQLite database
- `.paracell/cells/<cell>/`: Cell のディレクトリ。ワークスペースの写しで、TargetCell の git worktree は `.paracell/cells/<cell>/<source.path>`（`source.path: .` なら Cell のディレクトリそのもの）にでき、`workspace.copy` のファイルもここにコピーされる。source を持つ Target がある Cell の tmux window はここで起動する

SQLite の既存 CommanderCell 形式は読み込み時に CellGroup へ変換します。既存の CommanderCell ID を CellGroup ID として所属を復元し、次の変更時に新形式を transaction 内で保存します。命令、状態、version、関連 Cell とリソース情報は保持し、不正な所属参照はエラーとして扱います。新規作成では CellGroup と各 Cell に別々の ID を割り当てます。

旧形式の `.paracell/state.json` は読み込みません。
