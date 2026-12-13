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

チケットの作業が終わったら（PR が merge されたなど）、`paracell done` で、関連する TargetCell / DependencyCell の worktree、tmux workspace、container、network の片付けと、開発チケットと Plan の削除をまとめて行います。

```sh
paracell done 123
```

### paracell の受け持ち

paracell は、開発の 3 つのループのうち内側のループだけを受け持ちます。

| ループ | 受け持つもの |
| --- | --- |
| 外側 | チケットの管理。どのチケットをやるか、終わったかを決める（paracell の外） |
| 内側（paracell） | 始めてよいかの判定（Plan と宣言ファイル）、Cell での並行開発、片付け |
| agent | 実装、レビュー、PR の作成、レビューコメントへの対応（Cell の中の agent） |

- 開発チケットはステータスを持ちません。ID、issue、タイトルだけを持ち、Cell（CellGroup）があれば開始済み、なければ開始前です
- Cell は実行開発環境を提供するだけで、AI agent の稼働状況（`pending` / `ready`）だけを持ちます
- push・PR の作成・レビューへの対応は Cell の agent が行います（`paracell-implement` skill）。paracell は PR を見ません
- `done` / `abandon` / `dequeue` は、もうないチケットに対しては何もせず成功します。外側のループが同じコマンドをリトライしても安全です

| コマンド | 対象 | すること |
| --- | --- | --- |
| `paracell done <issue>` | 開始前・開始済み | Cell を `clean` と同じく片付け、チケットを消し、Plan を外す（チェックなし） |
| `paracell abandon <issue>` | 開始済み | チケットを消し、Plan を外す。Cell は残すので、人が確認して `paracell clean` する |
| `paracell dequeue <issue>` | 開始前 | チケットと Plan と Queue entry を消す |

### キュー: 同じファイルを触る Cell を順番に動かす

並べて動かす Cell どうしが同じファイルを変えると、あとで git のコンフリクトになります。`paracell queue` は、`.paracell/plans/<issue>.paths` に宣言した変更予定のファイルを読み、開発チケット、そのチケットの Plan（変更予定のパスと順番）、Queue entry（Cell を作るときの template・prefix・command）を一度に登録します。どれかが弾かれたら何も残しません。キューのチケットの Cell を作る（fork する）のは `paracell start <issue>` だけです。どのチケットをいつ始めるかは呼ぶ側（人や外側のループ）が決め、paracell は前にある Plan とぶつかるチケットの開始を拒否します。ぶつかるチケットは、先行するチケットが `done` / `abandon` / `dequeue` されて Plan が外れるまで開始できません。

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
# => ready 201 (paracell start 201 starts it)
# 201 と internal/app/cli.go が重なるので待つ
paracell queue 202 --title "queue コマンドを足す" --template self
# => waiting 202 for 201
paracell start 201              # 201 の Cell を作る
paracell start 202              # => error: issue 202 cannot start yet: it waits for issues 201: earlier plans change the same files
paracell planned internal/      # 登録されているチケットの Plan が宣言しているパスを引く
paracell done 201               # 201 の Cell を片付け、チケットを消し、Plan を外す
paracell start 202              # 202 を開始する
```

| ルール | 内容 |
| --- | --- |
| 宣言 | ワークスペースの `.paracell/plans/<issue>.paths` に、`modify <path>`（既存のファイル。削除もここ）と `create <path>`（新しいファイル）を 1 行に 1 つずつ、1 つ以上書く。ファイルがない・宣言が 1 つもない・種類が `modify` / `create` 以外・パスがない行があるとエラー（行番号つき）で、何も登録しない。paracell はこのファイルを読むだけで、作成も削除もしない。パスはワークスペース（`paracell.yaml` のあるディレクトリ）からの相対パスで、ファイルだけ。絶対パス・`..`・末尾 `/`・glob はエラー。rename は扱わない |
| タイトル | `--title` は必須。空白を詰めて空でなく、制御文字や書式文字（ESC や bidi の上書きなど）を含まなければよく、長さの上限はない。`ls`・`planned`・TUI のラベルになり、長いものは省略して表示する |
| 衝突 | 宣言したパスが 1 つでも重なれば衝突。後から入ったチケットが、先に入ったチケットの後ろに並ぶ |
| modify の検証 | ディスクにある、または前の Plan が create と宣言している。どちらでもなければエラー |
| create の検証 | ディスクにも、ほかの Plan の create にもない。あればエラー |
| 検証のタイミング | キューに入れる時だけ。違反はまとめて 1 つのエラーで返す。存在しない template・prefix、空のタイトル、同じ issue のチケットや Cell もここでエラーになる |
| 開始 | `paracell start <issue>` が、前にぶつかる Plan が残っていなければ Queue entry の設定で Cell を作る。残っていれば開始せず、待っている相手の issue を示してエラーにする。Queue entry はチケットを消すまで残る。先行するチケットを `done` / `abandon`（TUI の `m` `m` / `a` `a` も）するとその Plan が外れ、後ろを `start` で開始できる |
| 取り消し | 開始前のチケットは `paracell dequeue <issue>`、開始済みのチケットは `paracell abandon <issue>` で消せる。自分の create したファイルを後ろの Plan が modify していると、`dequeue` / `abandon` は拒否して依存している issue を表示する（`done` は外せる。作ったファイルはディスクにあるため） |
| 対象外 | `fork` で直接作った Cell はチケットを持たず、キューの判定に入らない。`fork` の動きは変わらない |

- 開始の fork が途中で失敗した Cell は `failed` で残り、チケットは開始済みのまま後ろを待たせます。`paracell abandon` と `paracell clean` をしてから入れ直してください。Cell を作る前に失敗したチケットは開始前のまま残り、もう一度 `start` するとやり直します
- 宣言を直すときは宣言ファイルを直し、`dequeue` して入れ直します
- `paracell ls` と TUI は、待ちのチケットのタイトルと待っている相手も表示します
- 2.0.0 の `.paracell/state.db` は開いたときに移行します。`merged` / `excluded` のチケットは消して Plan と Queue entry を外し、チケットのステータス列と Review のテーブルを消します。その Cell はチケットのない Cell として残るので、`paracell clean` で片付けてください

#### `paracell start <issue>`

`paracell start <issue> [--headless]` は、キューのチケットを開始する（fork する）唯一のコマンドです。どのチケットをいつ始めるかは呼ぶ側が決めます。

1. 前にぶつかる Plan が残っていなければ、Queue entry の設定で Cell を作り、`started <issue>` を出す
2. 残っていれば開始せず、待っている相手の issue を示してエラーにする（`issue <issue> cannot start yet: it waits for issues <issue>, ...: earlier plans change the same files`）

- 開始済み（Cell がある）のチケットには何もせず `already started <issue>` を出して成功する。リトライしても安全です
- キューにないチケットはエラーになります
- Cell を `clean` したチケットは、もう一度 `start` すると開始し直します
- PR は見ず、Cell を片付けません。片付けは `done` か `clean` で行います
- `--headless` を付けると、tmux のセッションとそのウィンドウを作らず、worktree・Cell のディレクトリ・コンテナだけを用意します。端末なしで動く agent（`claude -p` など）向けです。そうした Cell でも `ls`・`done`・`abandon`・`clean` は動きますが、`view` では入れず、workspace がないことをエラーで伝えます（`cell <cell> has no workspace because its workspace driver is headless`）。付けなければ今までどおりセッションを作ります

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
  CELL          TEMPLATE  QUEUE  STATUS
> CLI の出力…   feat      -
  456           fix       -      ..
  queue を足す  -         wait 201

  go root
```

- `j` / `k`: 移動
- `tab`: cell 一覧と template 一覧のフォーカス切り替え
- `l`: cell に入る
- `m` `m`: チケットを `paracell done` する（Cell を片付け、チケットを消し、Plan を外す。戻せないので 2 回押して確認する）
- `a` `a`: 開始済みのチケットを `paracell abandon` する（チケットを消し、Plan を外す。Cell は残す。戻せないので 2 回押して確認する）
- `d` `d`: clean
- template 一覧で `y` `y`: issue 番号入力モード
- issue 番号入力後 `enter`: fork
- `q`: 閉じる

ラベルはチケットのタイトル（長いものは省略する。チケットのない Cell は Cell 名）です。開始前のチケットは、ぶつかる Plan がなければ `ready`、あれば `wait <待っている相手>` を表示し、開始済みのチケットとチケットのない Cell は `-` を表示します。PR の番号や進み具合は表示しません。チケットのない Cell で `m` や `a` を押すとエラーを表示します。`m` `m` / `a` `a` で Plan が外れると、待っていたチケットを `paracell start` で開始できます。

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
paracell start <issue> [--headless]
paracell view
paracell ls
paracell clean <cell> [--force]
paracell pending
paracell ready
paracell done <issue>
paracell abandon <issue>
paracell exit
paracell factory [--address <host:port>] [--namespace <namespace>] [--task-queue <task-queue>]
paracell version
paracell --version
```

- `init`: `paracell.yaml`（なければ）と `.paracell/state.db` を用意し、`.claude/settings.json` に Claude Code の `pending` / `ready` hook を入れる（既存の内容は残し、あれば足さない）
- `fork`: issue 用の cell を作る。`--command` で template に渡す初期命令を指定できる。option の順序は任意。開発チケットは作らない
- `queue`: `.paracell/plans/<issue>.paths` に宣言した変更予定のファイルを読み、開発チケット・Plan・Queue entry を一度に登録する（開始はしない）。`--title` に issue のタイトルを渡す（必須）。ぶつからなければすぐ開始できると出し（`ready <issue> (paracell start <issue> starts it)`）、ぶつかれば待つ相手を出す（`waiting <issue> for <issue>, ...`）。そのほかの option は fork と同じ。宣言はコマンドの引数では渡せず、宣言ファイルからだけ読む。同じタイトル・template・prefix・command・宣言のパスでもう一度 `queue` すると、何も変えずに成功する
- `planned`: 登録されているチケットの Plan が宣言しているパスを `KIND`・`PATH`・`ISSUE`・`TITLE` で一覧する。`prefix` を渡すとパスの前方一致で絞り込む
- `dequeue`: 開始前のチケットと Plan と Queue entry を消す。開始済みのチケットや、後ろの Plan が依存しているチケットにはエラーになる（依存している issue を表示する）。チケットがなければ何もせず成功する
- `start`: 指定した issue のチケットを、前にぶつかる Plan がなければ開始する（[`paracell start <issue>`](#paracell-start-issue)）。キューのチケットを開始するのはこのコマンドだけ。開始済みなら何もせず成功する。`--headless` を付けると tmux のセッションを作らずに worktree・Cell のディレクトリ・コンテナだけを用意し、その Cell でも `ls`・`done`・`abandon`・`clean` は動くが `view` では入れない
- `done`: 指定した issue のチケットの Cell を `clean` と同じく片付け、チケットを消し、Plan を外す（待ちが解けたチケットは `start` で開始できる）。Cell の外から使う。チケットがなければ何もせず成功する。戻せない
- `abandon`: 指定した issue の開始済みのチケットを消し、Plan を外す。Cell は残すので、人が確認して `paracell clean` する。後ろの Plan が依存していると拒否して依存している issue を表示する。チケットがなければ何もせず成功する
- `view`: TUI で cell を操作する
- `ls`: cell一覧（ラベルはチケットのタイトルで、長いものは省略する。チケットのない cell は cell 名）と作成状態、work status を出す。failed cellでは失敗工程と直近errorも1行で表示する。キューで待っているチケットがあれば、続けて `WAITING`・`TITLE`・`BLOCKED_BY` の表を出す
- `clean`: cell の worktree / Cell のディレクトリ（コピーしたファイルを含む）/ container / session を片付ける。チケットの有無にかかわらず片付ける。チケットと Plan は残す（チケットも終えるときは `done` を使う）
- `pending` / `ready`: `PARACELL_CELL` の status を変える
- `exit`: tmux client を detach し、`paracell` を実行した元のシェルとディレクトリに戻る
- `factory`: ソフトウェアファクトリーの Temporal worker を起動する（[ソフトウェアファクトリー](#ソフトウェアファクトリー)）。Ctrl-C か SIGTERM で止まる

チケットのタイトルは表示専用で、cell の指定には CommanderCell ID、CellGroup ID、Issue、Name を使います。

## ソフトウェアファクトリー

`paracell factory` は、GitHub Projects のボードからのチケットの取得、キュー登録、開始、実装、完了までを Temporal で回す worker を起動します。Temporal サーバーは別に起動しておきます。

| workflow | ID | 起動 | すること |
| --- | --- | --- | --- |
| enqueue | Schedule `paracell-enqueue` | 5 分ごと（前の回が動いていれば飛ばす） | ボードを読む。Status が「実装待ち」で、engine に未登録で失敗ラベルの付いていない open な issue を古い順に、headless の `claude -p` が paracell-queue スキルでキューに登録し、登録できたら `ticket.enqueued` を発行する。カードを「計画中」か「実装対象外」に戻された開始前のチケットには `ticket.withdraw` を、not planned で閉じられたチケットには `ticket.not-planned` を送り、Ticket でない not planned の issue はカードを「実装対象外」にする |
| dispatch | `dispatch` | `ticket.enqueued`・`ticket.finished` と、Schedule `paracell-dispatch`（1 時間ごと） | 待っているチケットを `maxImplementing` まで `paracell start --headless` と同じく開始し、`ticket.started` を発行する |
| ticket | `ticket-<issue>` | `ticket.enqueued` / `ticket.started` | Cell の worktree で `claude -p` に実装から PR 作成までを任せ、`reviewPollInterval` ごとに PR の状態を読む。PR のコメントとレビューは読まず、agent を `--resume` で再開するのは `ticket.instruct` の指示だけ。merged なら `paracell done`、closed なら `paracell abandon` と同じく終える。手順の節目でボードの Status を書く |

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

### 起動する

1. Temporal サーバーを起動する。

   ```sh
   temporal server start-dev
   ```

2. `paracell.yaml` の隣に `paracell-factory.yaml` を置く。engine はこのファイルを読みません。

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

3. project root で worker を起動する。`gh` と Claude Code にはログインしておきます。ボードを読み書きするので、`gh` のトークンに `project` の権限を足します（`gh auth refresh -s project`）。秘密情報は設定ファイルに書きません。

   ```sh
   paracell factory
   ```

   接続先はフラグ、環境変数、既定値の順に決まります。

   | フラグ | 環境変数 | 既定値 |
   | --- | --- | --- |
   | `--address` | `TEMPORAL_ADDRESS` | `localhost:7233` |
   | `--namespace` | `TEMPORAL_NAMESPACE` | `default` |
   | `--task-queue` | `PARACELL_FACTORY_TASK_QUEUE` | `paracell-factory` |

   起動すると Schedule `paracell-enqueue` と `paracell-dispatch` がなければ作ります。

### 人が手を入れる

- 実装中のチケットに指示を送ると、動いている agent を止め、指示を足して同じセッションで再開します。

  ```sh
  temporal workflow signal --workflow-id ticket-212 --name ticket.instruct --input '"既存のヘルパーを使って"'
  ```

- 失敗は状態にせず、失敗ラベル（既定 `要対応`）と issue への 1 回のコメントで知らせます。カードは止まった列に残ります。コメントには止まった段階、engine やスキルが返したエラー、人がすることを書きます。issue を直してラベルを外すと再試行します。ラベルを付けるのは次の 2 つだけです。
  - チケットの中身が原因でキューに登録できなかったとき（変更範囲が特定できない、宣言が既存のファイルや plan と矛盾する）。カードは「実装待ち」のままです。
  - 後ろの Plan が依存していて abandon できないとき。5 分ごとに issue のラベルを読み、ラベルが外れると abandon をやり直します。
- 前提のチケットがまだキューにないときと enqueue の一時的なエラーはラベルを付けず、次の回に再試行します。
- `ticket-<issue>` の中のエラー（agent の失敗、PR がない、Cell や PR が読めない、`paracell done` や `abandon` やボードの書き込みの失敗）は Temporal の activity のリトライに任せます。リトライでも失敗すると、その workflow はエラーで終わり（Failed）、ラベルもコメントも付けません。カードは止まった列に、engine のチケットは開始したまま残り、enqueue はそれを拾い直しません。Failed の workflow を定期的に確かめ、エラーを読んで原因を直してから、`paracell done`・`paracell abandon` とボードのカードで手で終えます。

  ```sh
  temporal workflow list --query 'WorkflowType = "ticket" AND ExecutionStatus = "Failed"'
  temporal workflow show --workflow-id ticket-212
  ```
- issue を not planned で閉じると、どの段階でもカードを「実装対象外」にします。開始前（キュー済み）なら `paracell dequeue` と同じく取り消し、実装中・PRレビュー中なら動いている agent を止めて `paracell abandon` と同じく中止します。Cell は残すので、片付けは `paracell clean` で行います。

### 状態を Temporal に持っていた factory から移る

#226 で `ticket-<issue>` は状態を持たなくなり、ボードの Status 列が状態の正本になりました。workflow のコードが変わったので、動いている `ticket-<issue>` は新しい worker で replay できません（nondeterminism で失敗します）。新しい worker を起動する前に、動いている `ticket-<issue>` をなくします。

1. 古い worker を動かしたまま、動いている `ticket-<issue>` を一覧する。

   ```sh
   temporal workflow list --query 'WorkflowType = "ticket" AND ExecutionStatus = "Running"'
   ```

2. 一覧が空になるまで古い worker で終わるのを待つ。待たない場合は、古い worker を止めてから残りを終了させる。

   ```sh
   temporal workflow terminate --query 'WorkflowType = "ticket" AND ExecutionStatus = "Running"' --reason "factory board status migration"
   ```

3. 終了させたチケットのうち、まだ開始していないものは、dispatch が開始するときに `ticket.started` で `ticket-<issue>` を作り直します。開始済みのものは engine に開始したまま残り、拾い直されないので、PR が merged なら `paracell done`、closed なら `paracell abandon` で手で終え、ボードのカードを「Done」か「実装対象外」に動かす。
4. 古い worker を止め、新しい worker を起動する。namespace に残った Search Attribute `TicketStatus` は使わなくなるだけなので、消さなくてかまいません。

### #212 の factory から移る

#212 の factory からは、チケットの取り方、状態、signal、activity が変わり、動いている `ticket-<issue>` を新しい worker で続けられません（replay が nondeterminism で失敗します）。新しい worker を起動する前に次を行います。

1. 古い worker を止め、動いている `ticket-<issue>` を一覧して終了させる。`NeedsHuman` の状態と `ticket.retry`・`ticket.abandon` の signal はなくなりました。

   ```sh
   temporal workflow list --query 'WorkflowType = "ticket" AND ExecutionStatus = "Running"'
   temporal workflow terminate --query 'WorkflowType = "ticket" AND ExecutionStatus = "Running"' --reason "factory board migration"
   ```

2. 終了させたチケットのうち、まだ開始していないものは、dispatch が開始するときに `ticket.started` で `ticket-<issue>` を作り直します。開始済みのものは engine に開始したまま残り、拾い直されないので、`paracell done`・`paracell abandon` で手で終える。
3. `paracell-factory.yaml` を新しい形に直す。古いファイルは `field select not found` のような YAML のエラーで拒否されます。
   - `tickets.select` を消す。ボードの「実装待ち」から取ります。
   - `tickets.failedLabel` を `tickets.failureLabel` に改名する。省略すると `要対応` です。
   - `tickets.project.owner` と `tickets.project.number` を足す。Status の名前がボードと違えば `tickets.status` に書く。
4. `gh auth refresh -s project` で `gh` のトークンに `project` の権限を足し、新しい worker を起動する。

### PR のコメントを読んでいた factory から移る

#225 で `ticket-<issue>` は PR のコメントとレビューを読まなくなり、PR を読む activity が `PullRequestReport` から `PullRequestState` に変わりました。`InReview` で動いている `ticket-<issue>` は新しい worker で replay できません（nondeterminism で失敗します）。新しい worker を起動する前に次を行います。

1. 古い worker を止め、`InReview` で動いている `ticket-<issue>` を一覧して終了させる。

   ```sh
   temporal workflow list --query 'WorkflowType = "ticket" AND ExecutionStatus = "Running" AND TicketStatus = "InReview"'
   temporal workflow terminate --query 'WorkflowType = "ticket" AND ExecutionStatus = "Running" AND TicketStatus = "InReview"' --reason "factory pull request state migration"
   ```

2. 終了させたチケットは engine に開始したまま残り、拾い直されないので、PR が merged なら `paracell done`、closed なら `paracell abandon` で手で終え、ボードのカードを動かす。
3. 新しい worker を起動する。

### `run.sh` と launchd から移る

1. launchd のジョブを止めて外す（`launchctl bootout gui/$(id -u)/<label>`、`~/Library/LaunchAgents/<label>.plist` を消す）。
2. `run.sh` が選んでいた issue をボードに載せて Status を「実装待ち」にし、`paracell-factory.yaml` の `tickets` にリポジトリとボードを書く。
3. `run.sh` が付けていたキュー登録済み（`paracell-queued`）や失敗（`paracell-failed`）のラベルは、factory では engine の登録と `要対応` で見分けるので外してよい。
4. Temporal サーバーを起動し、`paracell factory` を起動する。常駐させるときは、launchd のジョブの `ProgramArguments` を `paracell factory` に置き換え、`WorkingDirectory` を project root にする。
5. `run.sh` を消す。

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
- `providers.review` はなくなった。push と PR の作成は Cell の agent が行う。古い設定に残っていても無視する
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
