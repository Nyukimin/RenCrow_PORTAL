# PORTAL／StoryPlayer 固定Package最小再生限定契約

2026-11-11 ren2技術判断・両ownerレビュー前提の契約明記であり、Sol判断で限定採用した既存契約とは区別する。

対象範囲: 固定Package（package_id＋revision、開発・fixture環境の1作品）をPORTALブラウザで画面・音声再生する最小縦断経路の限定契約。dynamic WORLD操作、Canon採用、retention/prune、189項目全体のschema化、認証claimの本番運用は本契約の対象外（§13.1/§13.4/§13.6/§13.7の判断待ちとして保留。未決定nullや未対応機能を成功扱いしない）。

- 最小Entry: 検証済み固定Packageのみ。presentation.jsonは既存の決定的検査（StoryPlayer internal/presentation Checkのpinned path/UTF-8/JSON単一文書/SHA-256一致。全文法は未合意blockedのまま）を通ったもののみを再生入力とする。未決定nullのfieldは合意済み語彙への変換・補完をしない。
- 最小表示面（本契約で扱うのはこの6面だけ）: 本文表示、字幕表示、image asset表示、voice音声再生、choice受理、resume（session再開）。189 mapping出典でこれら関連entryの実在は確認済み（mode=copy/copy_array_contents、owner=StoryPlayer）。
- 最小Action（ブラウザ→owner）: advance（次シーン）、choose（option_id）、session保存、resume。この経路でWORLD／CORE／Canon／Memory APIは呼ばない（既存仕様§7・§8のsession-domain境界を維持）。
- renderer capability/profile: PORTAL側rendererは上記6能力のみをcapabilityとして宣言する。capability/profile registryの全体設計は§13.6の判断待ちとして保留し、本契約はこの6能力の限定宣言に留める。
- 同一page音声・utterance coordinatorのowner: PORTAL（既存仕様「Browser Main／PinP・同一page音声CoordinatorはPORTAL所有」＝spec:37,199）。同一page内の音声は直列化し音声重複を抑止する。StoryPlayer側はvoice assetのSHA-256とvoice_idをmanifest/presentationから決定的に提供するだけで、音声スレッドを保持しない。PORTAL側coordinatorは実測2026-11-11時点で `internal/portal/web/audio_coordinator.js`（pure decisionのみ）に実装済みで、同一page直列化・queue→releaseでの開始・同一audio二重開始なしを node 行為検査が確認している（効果発火は既存経路のまま）。
- session owner: StoryPlayer（既存SaveSession／ResumeのJSONファイル形式をそのまま使用）。PORTALはsessionファイルへのポインタのみ保持し、再生状態を二重永続化しない（既存仕様「固定再生位置、選択、表示設定はPlaybackSessionが所有しWORLD snapshotやCORE Memoryへ昇格しない」＝spec:36）。
- identity／hash: 表示・音声の対象はすべてpackage manifest／presentationのpinned pathとSHA-256で特定し、ブラウザ実測前に既存Verify／Checkで検証済みであること。
- 実装・受入順（この順）: ①本契約（両repoへの明記・この文書）→②StoryPlayer側の読み取り専用projection（既存owner API OpenExisting／Verify＋presentation Check＋playback Start／Choose／Advance／Resume／SaveSessionの再利用。新規public CLI・schema追加なし）→③PORTAL側の最小結線（既存entry pointと上記coordinator直列化）→④開発・一時環境でのブラウザ実測（1作品の表示・音声・選択・再開。source／package revision、asset hash、session状態、音声重複抑止を実測で確認）。CLI検査の期待blocked一致を利用者再生成功としない。契約文書だけで全体完了としない。

## 参考事実（実測・2026-11-10）

- CORE既存認証: `internal/adapter/viewer/memory_owner_handler.go:659 memoryOwnerBearerAuthorized()`（Bearer検証・定時間比較、401判定は662-664行）、`cmd/rencrow/runtime_storyplayer_read_bridge.go:315 storyPlayerReadBearerAuthorized()`（SHA256比較、grant未設定／owner不一致で403は319-322行）、`cmd/rencrow/tts_audio_access_owner.go:382 authorize()`（authorityKind分岐で401／403）。
- CORE read bridge: `runtimeStoryPlayerReadRouteHandler()`（runtime_storyplayer_read_bridge.go:357）は設定があればhandlerを返し、設定なしではnil（登録スキップ＝default deny維持）。route実体は設定依存で本番未配線。
- CORE既存grant判定: `internal/domain/dialogueauthoring/gate.go:245 Authorize()`（grant.Scope対action.Scope・grant.Status）、同:320 CheckJobFreshness()（pin.GrantID対grant.GrantID）。credential/grant/owner/project/scope対応はfixture／gateテスト経由のみ（本番設定との区別は未確認のまま）。
- PORTAL→ブラウザ再生経路の認証: `/viewer/idlechat/playback`（cmd/rencrow/runtime_idlechat_handlers.go:430-436）はBearerではなくX-RenCrow-Client／X-RenCrow-Interaction-Profile検証で、principal（X-RenCrow-Authenticated-Actor）は任意（436-439行）。本最小スライスで認証が必要になるのはCORE API（例: /tts/audio の ttsAudioAccessOwner.authorize()＝tts_audio_access_owner.go:382-427）を呼ぶ境界から。PORTAL自前の静的配信（internal/portal/server.go:160-167 /assets/）は現状grepでStoryPlayer参照0件（未接続）。
- PORTAL既存のブラウザ制御検査: internal/verify/browser_live.go（chromedp）・cmd/rencrow-portal-verify/main.go。

## 実測（開発・一時環境・2026-11-11／受入順④）

決定的CLI処理までを実測した。実ブラウザ検証は下記の実測不足により未実施（この単位の実測結果のみを報告し、全体完了は宣言しない）。

- 単独実行の決定的検査: `go test -count=1 ./internal/portal` exit 0、`go test -count=1 ./internal/readadapter` exit 0。
- 一時dirへ produce（既存CLI・testfixtures読み取り専用）exit 0: package_id `test.package.static-e2e` / revision `1` / story_project_id `test.story.contract-fixture` / manuscript_revision `test.manuscript.1` / bindings `test.binding.base|a|b`（world `test.world.contract-fixture`）。input_hash `2decb0d891b6c782296149c7fddf1159f89a2314bb02c0b6332dc041bcf683e0`、manifest_sha256 `581fdff1c2f254c548cd02db152c4d3beef3674475c3c47761aad3f962204215`、presentation_sha256 `58a1ce3d117dbb213974f6a8d547965390fdd082cc90d0577cfff61da4051de3`、`assets/valid_image.png` sha256 `08d2521273459ce20781173ac9cbf8f162880a70420b236ab5641a795bb02b54`（入力fixture実測と一致）。
- validate exit 3: schema valid／graph valid／semantic blocked（SEM_ASSET_LICENSE・SEM_RENDERER_PROFILE・SEM_CAST_CONTEXT・SEM_PRESENTATION_BODY_GROUNDING・SEM_WORLD_REFERENCE）／presentation blocked（PRES_GRAMMAR_UNRESOLVED）／asset valid。play exit 3（playback.start・playback.choose・playback.advance valid）、resume exit 3（playback.resume valid）。session状態実測: current_scene_id `test.scene.epilogue`、選択履歴 `test.choice.route`/`test.option.a`→`test.scene.a`、done `true`。grammar未合意のままなので CLI検査の blocked 一致を利用者再生成功とは区別する。
- 実ブラウザ検証に現物で不足しているもの: ①PORTAL／StoryPlayerに実行可能な playwright 導入が無く、既存検査器は `POST /api/chat/viewer/send` 要求のみを通す chat送信E2E専用（browser check は tailscale published route＋明示auth＋allowlisted runner 必須）。②静的配信は `//go:embed web/*` のみで、package の presentation／asset をブラウザへ渡す既存入口が無い。③choose／resume の既存routeは無く404（テストが本単位での未結線をpin）。④音声は `/viewer/tts/audio`（CORE proxy）経由のみで、fixture package に voice asset が存在しない。
