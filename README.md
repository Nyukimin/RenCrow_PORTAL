# RenCrow_PORTAL

RenCrow_PORTALは、MioやShiroが部屋の中で会話するAI VTuber形式の画面を、外部利用者が閲覧・操作するための独立Webポータルです。デバッグViewer、状態の正本、演算処理は持たず、`RenCrow_CORE`のPublic APIへ許可した要求だけを中継します。

`RenCrow_ASSISTANT`との連携後は、個人・家族の予定、Routine、通知履歴、端末設定を表示・操作するWeb clientにもなります。生活Routine、PUSH、delivery状態の正本はASSISTANTであり、PORTALへ複製しません。現在の実装はCORE proxyのみで、ASSISTANT API連携はplannedです。

## 標準Go配布

標準artifactはGo binary `rencrow-portal`と`go:embed`したbrowser assetです。
JavaScriptは利用者のbrowserで実行するため、Node.js runtimeを標準installerへ要求しません。
PORTALはPython／Node.js server、独自の会話runtime、物理backendを同梱しません。
標準配布の正本は
[RenCrow_COREの「標準Go配布境界」](https://github.com/Nyukimin/RenCrow_CORE/blob/main/docs/04_アーキテクチャ概要.md#標準go配布境界)
です。

PORTAL serverはUbuntu、Windows、macOSのnative Go binaryとして同じCORE proxy contract、
Config、health、errorを提供します。PORTALはWSLや外部databaseを標準依存にせず、CUDA用WSLを
含む物理computeへ直接接続しません。

`GET /health/live`はPORTAL Go processだけのliveness、`GET /health/ready`はCORE Public APIを
含むreadinessです。COREへ到達できない場合もprocessはliveのまま、readinessだけが503と
`status=unavailable`を返します。
Build identityの取得方法とPORTAL artifact一覧は[owner wiring](docs/build-identity.md)を参照してください。共通schemaは中央の[build identity仕様](https://github.com/Nyukimin/RenCrow_EcoSystem/blob/main/docs/build-identity.md)が正本です。

## モード

- `IdleChat`: AI VTuberの部屋を閲覧する画面。可視presenceを登録し、完成成果物を明示操作で再生する
- `Chat`: AI VTuber画面に加えて、会話送信、会話相手の選択、TTS再生、STTマイク入力。可視の間はIdleChat再生と夜間制作を止める
- `Games`: ゲームとAgentの選択、Agent-owned sessionの起動、GAMES Observerの観戦、Retry／Start over。可視の間は前景presenceを持つ

公開modeは`Chat`、`IdleChat`、`Games`の3系統です。

### RenCrow_BOARD（ローカル・Tailnet利用）

ローカルBOARD MVPは`rencrowctl board`で起動します。`board_url`未設定時は、PORTALを`localhost`、`127.0.0.1`、`[::1]`で開いた場合だけ共通ブランド欄に`BOARD（この端末）`が表示され、新しいtabで固定URL `http://127.0.0.1:18792/`を開きます。

別PCからTailnet経由でBOARDを使う場合は、BOARDをloopbackで維持したままTailscale ServeのHTTPS URLを`board_url`または`RENCROW_BOARD_URL`へ明示設定します（例: `https://<SelfDNS>:8443/`）。設定済みURLはPORTALを開いた端末にかかわらず表示します。BOARDの管理認証はPORTALと独立しており、管理キーをPORTALへ渡したりBOARD管理APIをproxyしたりしません。認証cookieに`Secure`属性がある場合、browserから送信するにはHTTPSで開く必要があります。リンク表示条件は表示制御であり認証境界ではありません。

Luminaの素材確認は、認証済みPORTALの`/lumina`で行えます。これは表示確認専用の画面で、配置済みのプレビュー素材を使った立ち絵と表情切替を提供します。LuminaをChat／IdleChatのAgentとして公開するには、別途`.purupuru`正規パッケージとCORE側のActor契約を追加し、既存のキャラクター登録・同期経路へ統合します。

HOUSE_105の室内ビューは、認証済みPORTALの`/living`で開きます。既定は家全体のLCP viewで、`?view=lcp`と`?view=workplace`で切り替えます。どちらも同じcanvasとHOUSE_105のgeometry／boundsを保ったままカメラ視点だけを切り替えます。表示素材とシミュレーションは既定のプレビューです。設定JSONで`"enable_world_home": true`を指定すると、WORLD実データ表示が初期選択され、切替buttonからプレビューへ戻れます。この表示はGET `/api/living/world`からCOREの`/viewer/world/home`だけを読みます。PORTALは既存の入口認証を適用し、固定path・queryなしの読み取りだけを`portal-living` profileで中継します。WORLD tokenやbrowser credentialはCOREへ転送しません。CORE snapshotの`scene_sha256`とPORTALに埋め込まれたモデルのSHA-256が一致し、HOUSE modelの読み込みが完了した場合だけ、WORLD位置を表示します。移動はsnapshotの測定済み`move_points`とUTC活動時刻で補間し、所在地ラベルはCORE snapshotの`room_id`に従います。未接続・不一致時はWORLD表示を停止して利用不可を表示します。R04 mock-only World PoCとは別の読み取り経路です。

Workplaceでは同一originの`GET /api/living/heartbeat`だけを通じ、COREの固定loopback `GET /viewer/living/heartbeat`が返す8体の状態を各avatar頭上のbubbleへ表示します。Relayは登録済み8 actorと許可enumだけを再構成し、titleは公開可能なprivate slotのrunning／stoppingだけを表示します。失敗時と非表示中はbubbleを消します。

実行枠がwaitingのときは、COREが返す`routine_availability`と`ongoing_activity`から「休憩中」「就寝時間」「次の活動を確認中」を表示します。就寝時間は保存済みの予定上の状態であり、WORLDで実際に就寝したことの確認には使いません。日課の無効設定と取得失敗も区別し、実行中・確認中・停止中の仕事を日課表示で上書きしません。継続する活動の判断と保存はCOREが所有し、PORTALは行動やTaskを生成しません。旧COREがこれらのfieldを返さない場合は従来の実行枠表示を維持します。

座った休憩活動は、COREが実際の開始checkpointとfreshなWORLD座席snapshotを確認して投影した`sofa_reading`、`sofa_chat`、`dining_tea`、`dining_tea_chat`だけを表示します。待機中または実行中の日課で`routine_availability: "available"`の時に限り、「ソファで読書中」「ソファで会話中」「ダイニングでお茶中」「ダイニングでお茶・会話中」と表示します。Go relayも同じenumと状態の組み合わせを検証し、未知値や不整合値をgeneric 503で遮断します。座席だけから活動を推測せず、`dining_tea`はWORLD上の飲用確認を意味しません。

既存のBOARD参加者リンクとqueryは維持し、`agent`、`from=living`、`person`、`view`を引き継ぎます。BOARDから戻ると、室内の選択中personとviewを復元します。モデルは`internal/portal/web/living/assets/house-105.glb`に固定し、`HOUSE_105_review.blend`由来のprototypeをPORTAL向けに変換したものです（SHA-256: `602a80fee5ce300ecfd3bee8cb4b316f4b3c95a6fda207a14cc95e06aaac840e`）。PORTAL用GLBではLIVING正面の支柱2本と、正面・階段脇のivy cluster／vineを削除し、4つのワークデスクに既存椅子部品を再配置・複製して各2席（計8席）を設けています。階段、手すり、その他の植物は保持しています。人物表示には既存のLiving2D spritesを使います。

Chatでは会話対象のMio／Shiro／Kuro／Midoriを1体だけ中央表示します。IdleChatは切替buttonを持たず、画面表示直後からMioとShiroをChatと同じキャラクターサイズで同時表示します。画面幅を縦に4等分した左1/4をMioの中心、右1/4をShiroの中心とします。Chatのキャラチップは会話送信先と単独表示キャラを選択します。
Gamesの公開catalogにはNetHack、Survival Garden、Territory Commander、Herzog Zweiを登録しています。起動できるのはCOREのGames statusが`decision_mode=agent`を返し、かつ`supported_games`に含めたタイトルだけです。起動フォームでは1 Agentを選択し、ゲーム名に合わせた理由の入力例を表示します。COREはAgent identityと判断の正本、GAMES Observerは盤面とturn結果の正本です。PORTALは利用者向けの選択・session・観戦UIだけを持ちます。

Debug、Ops、Repair、設定変更などの管理APIは中継しません。

R04のmock-only World PoCは通常modeではなく、既定OFFの個別例外です。設定JSONで
`"enable_world_poc": true`を指定した場合だけ`/world-poc`と、GET-onlyの
`/api/world-poc/viewer/world/snapshot`、`/api/world-poc/viewer/world/stream`を公開します。
この画面はmock値を表示し、実空間の位置や最終アートを表しません。Chat／IdleChat／Gamesの
mode、Task／Event経路は利用しません。可視中は`other`前景presenceだけをCOREへ通知します。

表示範囲とHOUSE座標の対応は[WORLD / HOUSE表示仕様](docs/仕様/WORLD_HOUSE表示仕様.md)を参照します。R04 Mockの稼働・受入とは分けます。

ASSISTANT連携でも、読み取り画面からwrite actionを許可せず、他利用者のprivate data、secret、device credentialを中継しません。

## PuruPuruアバター描画

PORTALは[PuruPuruPNGTuber](https://github.com/rotejin/PuruPuruPNGTuber)の描画コードを`internal/portal/web/purupuru/`へ同梱し、iframeや簡易rendererを使いません。ChatのDOMとschedulerには選択中の1体、IdleChatにはMio／Shiroの2体、Gamesには4体を登録します。Chatの相手切替では、現在の1体を表示・更新したまま切替先をdetached shellで準備し、準備完了後にCOREのrecipient確認を行い、同期的にruntimeを交換します。準備またはCORE確認に失敗した場合はpending runtimeだけを破棄し、現在のavatarと選択状態を維持します。顔変形、髪揺れ、呼吸、瞬き、口差分、影、前後アイテムレイヤーはPuruPuru原版の処理を保持し、1本の`requestAnimationFrame` schedulerから登録済みavatarだけを更新します。IdleChatではKuro／MidoriをDOM生成しないため、対応するruntime初期化と画像asset通信も行いません。

| character | PuruPuru source package | runtime element |
| --- | --- | --- |
| Mio | `avatar-packages/Mio/Mio-refined-DRAFT.purupuru` | `<purupuru-avatar character="mio">` |
| Shiro | `avatar-packages/Shiro/Shiro-finish-v2-STATIC-v1.purupuru` | `<purupuru-avatar character="shiro">` |
| Kuro | `avatar-packages/Kuro/Kuro-materials-v4-STATIC-v3.purupuru` | `<purupuru-avatar character="kuro">` |
| Midori | `avatar-packages/Midori/Midori-independent-glasses-STATIC-v1.purupuru` | `<purupuru-avatar character="midori">` |
| Lumina (visual-only) | `avatar-packages/Lumina/Lumina_overlay6_PATCHED_ONLY_STATIC_v01.purupuru` | `<purupuru-avatar character="lumina">` |

各キャラは、6表情、前髪、後ろ髪、packageで定義されたitem layer、`default-settings.json`を持ちます。画像は透過PNGで同じキャンバス寸法に揃えます。表示サイズと4人の配置は`portal.css`が所有します。

口パクはテキスト長から疑似生成しません。COREから受け取ったTTS audioをWeb Audio APIの`AnalyserNode`へ接続し、実音声のRMS振幅を発話者の`AvatarInstance`へ渡します。会話の送信先はCOREの公開Agent IDである`mio`、`shiro`、`kuro`、`midori`を使い、画面上では`room-partner-mio`、`room-partner-shiro`、`room-partner-kuro`、`room-partner-midori`で示します。

PuruPuru更新時は手編集で差分を移植せず、同期コマンドで原版と生成runtimeを更新します。キャラの正本はフォルダ直下のLoose PNGではなく、上表の生成済み`.purupuru`です。同期処理がpackage内の表情、前後髪、item layer、`settings.json`を展開し、PuruPuru由来コードの帰属・Apache-2.0・改変表示を再付与します。生成テストは、同梱した原版`app.js`から`runtime-app.js`が再現できることも検証します。

```powershell
go run ./cmd/sync-purupuru -source internal/portal/web/purupuru -packages avatar-packages -source-commit 9dc1e735155faae8f54f9ee3076b52db7da36624
```

### アバター素材の差し替え

1. PuruPuru側で対象キャラの`.purupuru`を再生成し、上表のpackage名へ配置する。
2. 上記`sync-purupuru`を実行し、PORTALへ原版runtimeとpackage内容を同期する。
3. `file`またはImageMagickの`identify`で、PNGとして読めること、正方形であること、alpha channelがあることを確認する。
4. `make check`でtest、vet、PORTAL binary buildを実行する。
5. PORTALを再起動する。
6. source assetと稼働PORTALの配信assetが一致することを確認する。

```bash
sha256sum internal/portal/web/purupuru/assets/Midori/front-hair.png
curl -fsS http://127.0.0.1:18791/assets/purupuru/assets/Midori/front-hair.png | sha256sum
```

7. `http://127.0.0.1:18791/?mode=Chat`を実ブラウザで開き、4人の画像欠損、透過、動き、画面内配置をdesktop幅とnarrow幅で確認する。

PORTALは`//go:embed web/*`でassetをbinaryへ埋め込むため、ファイルを置き換えただけでは稼働中の表示は変わりません。必ず再ビルド・再起動します。`internal/portal/web/`配下の未参照ファイルもbinaryへ埋め込まれるため、旧画像や作業用バックアップはこのディレクトリへ残しません。vendored PuruPuruのライセンスとPortal固有差分は`internal/portal/web/purupuru/README.md`に記録します。

### ライセンスと配布範囲

RenCrow_PORTAL本体と`runtime-host.js`／`runtime-host.css`はルートのMIT License、Living previewの`vendor/three-kit.js`（Three.js r178、Three.js core／GLTFLoader／BufferGeometryUtilsを含む）はMIT License、PuruPuru由来の`app.js`／`index.html`／`styles.css`／生成`runtime-app.js`はApache License 2.0です。著作権・入手元・改変内容・現在の上流`NOTICE`の有無は`THIRD_PARTY_NOTICES.md`、各ライセンス全文は`internal/portal/web/living/vendor/THREE-LICENSE.txt`および`internal/portal/web/purupuru/LICENSE`を正本とします。

PuruPuru付属のdemo画像、スクリーンショット、アイコン、フォント、vendored MediaPipeは同梱しません。`internal/portal/web/purupuru/assets/<character>/`のPNGは、明示的に設定したRenCrowキャラクターpackageから展開したRenCrow素材であり、PuruPuru由来コードのライセンス範囲には含めません。

### Avatar管理Skill

PORTAL専用の`rencrow-avatar-manager` Skillは`skills/rencrow-avatar-manager/`を正本としてGit管理します。Codexから自動検出させる場合は、管理者権限を必要としないディレクトリジャンクションを作成します。

```powershell
powershell -ExecutionPolicy Bypass -File .\skills\rencrow-avatar-manager\scripts\install.ps1
```

SkillはPuruPuru package、PORTAL展開Asset、Chat／IdleChat配置、テスト、再ビルド、HTTP配信Asset、実ブラウザ表示を一連で検査します。

## Interaction profile

PORTALは、COREのChat／IdleChat／Games能力をWebで利用するInteraction profileです。

```text
RenCrow_PORTAL
  = RenCrow Interaction Client
  + Web Renderer
  + Chat / IdleChat / Games mode policy
```

CORE、PORTAL、CMD、ASSISTANTの間で揃えるのは、Chat、IdleChat、Games、recipient、event、
session、STT／TTS、Task、errorの意味です。PORTALはそれらをWeb画面へ投影しますが、
別の会話runtime、会話履歴、IdleChat状態、Task状態を持ちません。

| capability | PORTALでの表現 | 現在状態 |
| --- | --- | --- |
| Chat | `Chat`の会話・添付入力とmessage表示 | 実装済み |
| IdleChat | `IdleChat`の読み取り表示と、完成成果物の明示再生 | 実装済み |
| Games | Agent-owned gameの選択・起動・観戦・session lifecycle | 実装済み |
| recipient | browser tab内の選択と、送信requestの明示宛先 | 実装済み |
| STT／TTS | browser microphone、audio再生、ACK | 実装済み |
| CORE Task | 許可された状態・結果の表示 | CORE側APIに従う |
| ASSISTANT Routine／PUSH | 予定、通知、端末、履歴のcard／設定UI | planned |

同じ能力を全modeへ公開しません。`IdleChat`の利用者向け操作は読み取り専用で、期限付きの
surface在席通知と完成成果物の再生操作だけをstate-changingな例外とします。`Chat`と`Games`は各modeの明示allowlist
だけを操作可能とし、認証scopeとserver側認可も必要です。将来ASSISTANTのPUSHを表示する
場合も第二のmessage形式を独自に作らず、利用者、source、category、相関IDを保った
Interaction outputをWeb cardまたはmessageとして描画します。

PORTALが閉じていてもASSISTANTのRoutineとPUSHは動作しなければなりません。PORTALは
ASSISTANTの配信経路やschedulerにはならず、ASSISTANT Public APIのViewer／設定clientに
限定します。

## COREとの操作契約

PORTALは状態の正本を持たず、Chat操作をCOREのPublic APIへ通知します。

- 会話相手の切替は`POST /viewer/recipient-selection`で観測eventを発行し、実際の送信先は`POST /viewer/send`の`to`で確定する
- 可視画面はV2 `register → claim → heartbeat → release`を`POST /viewer/surface-presence`でCOREへ通知する。Chat／Games／その他画面は前景としてIdleChat再生と夜間制作を止める。送信は`foreground_ready`を確認し、IdleChat再生はCOREが許可した完成成果物だけを明示操作で始める。PORTALから`/viewer/idlechat/start|stop`は使用しない
- IdleChatの最下部は`再生`、`スキップ（次の話題）`、`前の話題`だけを公開し、`POST /viewer/idlechat/playback`でCOREのTopic Stock再生履歴を操作する。Stockの消費、順序、再生履歴はCOREを正本とする
- Chatは修飾キーを伴わない`Enter`で送信し、`Shift+Enter`で改行する。IME／FEPの変換確定では送信しない。会話・入力・主要状態表示の文字サイズは小／中／大の3段階とし、browser local storageへ保存する
- `POST /viewer/send`には`viewer_client_id`、現在のV2 presence参照、`input_source`、`user_id`、`device_name`を付け、COREが返す`root_task_id`をrequest / response相関の正本とする（Canonical ID統一によりlegacyの`job_id`は使用しない）。受付から同じ`task_id`を持つ利用者向け応答または終端errorまで、入力欄とMio／Shiro／Kuro／Midoriの切替をロックする
- ファイル、画面、カメラ画像は`multipart/form-data`の`attachments`として`POST /viewer/send`へ送り、PORTALからVision backendを直接指定しない。COREの公開上限である画像20 MiB、動画100 MiB、その他10 MiB、合計120 MiBをclient側でも先に検査する
- Chat会話欄は`message.received`、利用者向け`agent.response`、公開対象の`agent.progress`／`agent.acknowledge`を表示し、IdleChat会話欄は`idlechat.message`だけを表示してmode間で混在させない。処理中表示はpending requestと同じ`trace_id`の`agent.start`で更新し、`agent.thinking`やrouting／worker eventを会話本文にも処理開始判定にも使わない。`message_id`をSSE再接続時の重複排除へ使う
- `input_source`は手入力の`text`と音声確定入力の`stt`を区別する。`user_id=viewer-user`は観測用metadataであり認証主体ではない。`device_name`はbrowserが公開するOS／platform名とし、tab固有識別には`viewer_client_id`を使う
- Chatの固定WAV入力は`POST /stt/chat-input`を使い、PORTALからCORE、RenCrow_STTへ正規経路で中継する。IdleChatとGamesからはこの操作を公開しない
- PORTAL serverはCOREへのproxy requestへ`X-RenCrow-Client: RenCrow_PORTAL`と、modeに応じた`X-RenCrow-Interaction-Profile: portal-chat | portal-idlechat | portal-games | portal-other`を付ける。profileは能力policyであり認証credentialではない
- `auth_mode=tailscale_serve`では、loopbackで待ち受け、Tailscale Serveが付与する固定`Tailscale-User-Login`をPORTAL入口で検証する。page、asset、API、Gamesは未認証を401で拒否し、healthだけを公開する。raw loginとTailscale identity headerはCOREへ渡さず、PORTALが生成した`tailscale-sha256:<digest>`だけを`X-RenCrow-Authenticated-Actor`として上書きする
- Gamesはstatus、sessions、events、Observer、launch、sessionのRetry／Start overだけを許可する。`/viewer/games/decision`、`/viewer/games/result`、Observerのlaunch／frame／summary ingestは中継しない
- Games画面は`/viewer/games/observer`を同一origin iframeへ表示する。Observer responseだけを`SAMEORIGIN`とし、PORTAL pageとPuruPuru assetは引き続きframe不可とする
- Observerの動的style属性はObserver responseの`style-src`だけで許可し、inline scriptは許可しない。PORTAL本体のCSPへ`unsafe-inline`を追加しない
- PuruPuru overlayはiframe外へ置き、`bridge.decision_mode=agent`かつ`decision.agent_id=frame.persona`のObserverFrameにある`result.speech`だけをAgent発話候補とする。`decision.reason`やlocal brain出力を発話へ変換しない
- 接続元IPのforwardingとHTTP User-AgentはCORE側で操作元ログとして安全化して記録する
- TTSは`POST /viewer/active-control`で再生権を取得し、`GET /viewer/tts/audio`で音声を取得して、再生完了を`POST /viewer/tts/playback-ack`へ返す
- STTは同じactive-controlのinput権を取得し、`GET /stt`のWebSocketへ16 kHz PCM16を送る
- STTのerrorは範囲で扱いを分ける（`WS /stt`の`utterance.v1`はRenCrow_COREの`docs/06_Public_API仕様.md`を正とする）。`utterance_id`を持つerror（`stt_busy`など1発話の失敗）は状態行に短く表示するだけで、マイクとinput権を維持する。`utterance_id`を持たないerror（session-level）と、マイクON中の意図しないWebSocket closeは、マイクをOFFにしてinput権を解放し、理由を表示する。`final`／`cancelled`の`end_reason`は判定に使わず、未知の値（`silence`など）も通常の`final`として扱う。話し終わりの判定はRenCrow_STT側が持ち、PORTALはVADを持たない。自動再接続は行わない。この判定は純関数の`internal/portal/web/stt_events.js`が持ち、`internal/portal/webtest/stt_events.test.js`で検証する
- `IdleChat`はsurface在席通知と完成成果物の再生操作以外の更新操作を許可しない

Chat／IdleChatの排他表示、lease、複数tab、event／TTS filter、失敗時表示の詳細は
[`PORTAL_Chat_IdleChat排他ライフサイクル仕様`](docs/仕様/PORTAL_Chat_IdleChat排他ライフサイクル仕様.md)
を正とします。cross-module contractはRenCrow_COREの機能仕様、アーキテクチャ概要、Public API仕様を優先します。

## 起動

```bash
make build
./build/rencrow-portal
```

Windowsの配布用buildは次の入口を使います。

```powershell
.\scripts\build.ps1
.\build\rencrow-portal.exe
```

どちらのbuild入口も、binaryと同じ配布directoryへ`LICENSE`、`THIRD_PARTY_NOTICES.md`、`licenses/PuruPuruPNGTuber-Apache-2.0.txt`、`licenses/Three.js-MIT.txt`を配置します。EXEやZIPを配布するときは、このlayout全体を対象にします。

常駐運用ではuser serviceを使います。

```bash
make install-service
systemctl --user enable --now rencrow-portal.service
```

serviceは`~/.local/bin/rencrow-portal`を実行し、PORTALとCOREを別processとして管理します。
live設定の正本は`~/.rencrow/config/portal.json`、unit正本は
`systemd/user/rencrow-portal.service`です。listenやCORE接続先をunitへ複製しません。

`rencrow-portal`はConfigで定めた`task_id`と予約PORTで起動します。同一Taskの新しい
instanceを起動する場合は、前instanceを停止し、listener解放を確認してから同じ
PORTで置換します。別のPORTへ自動再割り当てせず、所有不明なlistenerは停止しません。
正本は
[RenCrow_COREの「予約PORTと同一Taskの置換起動契約」](https://github.com/Nyukimin/RenCrow_CORE/blob/main/docs/04_アーキテクチャ概要.md#予約portと同一taskの置換起動契約)
です。

既定値:

```text
PORTAL  http://127.0.0.1:18791
CORE    http://127.0.0.1:18790
```

設定ファイルを使う場合:

```bash
cp portal.example.json portal.json
./build/rencrow-portal -config portal.json
```

環境変数でも上書きできます。

```text
RENCROW_PORTAL_LISTEN
RENCROW_CORE_URL
RENCROW_PORTAL_AUTH_MODE
RENCROW_PORTAL_DEFAULT_MODE
RENCROW_PORTAL_CONFIG
```

## Workspace Migration Owner Hook

`rencrow-portal migration-hook`は、Workspace Migration Snapshotから呼び出す
PORTAL所有の固定CLI境界です。追加引数を受け取らず、標準入力の64 KiB以下のstrict JSON
objectを1件だけ処理し、標準出力へ64 KiB以下のreceiptを1件だけ返します。

- `config_validate`は、regular fileかつ非symlinkの`candidate_config`を既存の
  `portal.LoadConfig`で検証します。Config本文、path、credential、内部errorはreceiptや
  標準errorへ出しません。
- `state_describe`は`state_class=none`、`schema_revision=none`、
  `consistency_mode=none`を返します。PORTAL serverはPersona、Memory、会話、Jobなどの
  durable application stateを所有しないためです。

browserの`localStorage`、`sessionStorage`、cacheにある文字サイズ、recipient、TTS選択、
tab識別子などは各client deviceだけの表示・session情報であり、PORTAL serverのmigration
stateではありません。Migration Hookを理由にPORTALへstate storeを追加しません。

`auth_mode`は`disabled | tailscale_serve`です。既定はlocal開発互換の`disabled`ですが、外部向け正規構成は
PORTALをloopbackだけで待ち受けさせ、tailnet-onlyのTailscale Serveを前段に置き、
`auth_mode=tailscale_serve`を明示します。FunnelやPORTALの直接network bindをこの認証契約の代用にしません。

通常のDebug ViewerはCOREの`/viewer`に残ります。外部利用者向けViewerはPORTALが所有し、次の3 URLを公開します。

```text
http://127.0.0.1:18791/?mode=Chat
http://127.0.0.1:18791/?mode=IdleChat
http://127.0.0.1:18791/games
```

## 検証

Linux／macOSでは`go test ./...`で振る舞いを検証します。ローカルWindowsでは
`.test.exe`を生成する`go test`を使わず、repo内の`Tmp/test-runtime/`へ限定して
`go vet ./...`と`go build ./...`を実行します。

```powershell
.\scripts\test-local.ps1
```

Push済みcommitのUbuntu testとWindows build/vetは次のscriptから起動・確認します。

Full-system owner Evidenceの取得境界とfail-closed規則は
[`docs/調査/owner-evidence-self-collection.md`](docs/調査/owner-evidence-self-collection.md)を参照してください。

```powershell
.\scripts\test-github-ci.ps1
```

GitHub管理の`ubuntu-latest` runnerが`go test ./...`と`go vet ./...`を、
`windows-latest` runnerが`go build ./...`と`go vet ./...`を実行します。

### Reviewed replacement packages (2026-10-13)

The local source is avatar-packages/; see avatar-packages/README.md. Mio uses existing refined DRAFT pixels and provisional settings; Shiro uses finish v2, Kuro uses STATIC v3, and Midori uses the independent-glasses package. Lumina is a separate visual runtime (lumina, Lumina) with six-state brow/lash overlays above front hair. It is not a CORE Chat recipient or IdleChat participant. The existing four conversation choices and Mio/Shiro IdleChat layout remain in effect. Rig values are preserved, not tuned; live rendering and motion are unverified.

### Optional HOUSE skeletal character rendering

The public checkout uses the existing 2D presentation when no complete, digest-verified local HOUSE model pack is available. HOUSE 3D model files, source art, textures and preview captures are intentionally not published here. An authorized private user with a reviewed folder containing `manifest.json` and exactly five GLB files may stage that folder explicitly, from this repository root:

```sh
go run ./cmd/stage-house-sd3 -source "/path/to/authorized-local-model-folder"
go build -o build/rencrow-portal ./cmd/rencrow-portal
```

The staging command verifies the content against the local manifest, only writes the ignored local embedded directory, and refuses to replace different existing data. It does not fetch assets or change access control. Keep an asset-bearing source checkout/build and binary in authorized private storage; do not publish them in Git or public release/CI artifacts. A fresh public checkout needs no private pack and makes no model requests. The existing sprite fallback also handles an individual runtime GLB load failure. Visitor admission and current activity remain with the existing WORLD/CORE contracts.
