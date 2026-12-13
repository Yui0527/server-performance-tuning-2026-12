package usecase

import (
	"context"

	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/entity"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/errcode"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/external"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/repository"
	"github.com/aws/aws-xray-sdk-go/xray"
	"golang.org/x/sync/errgroup"
)

type ListEpisodesRequest struct {
	Limit    int
	Offset   int
	SeasonID string
	SeriesID string
}

type ListEpisodesResponse struct {
	Episodes entity.Episodes
	Series   entity.SeriesMulti
	Seasons  entity.Seasons
}

func (u *UsecaseImpl) ListEpisodes(ctx context.Context, req *ListEpisodesRequest) (*ListEpisodesResponse, error) {
	ctx, seg := xray.BeginSubsegment(ctx, "usecase.UsecaseImpl#ListEpisodes")
	defer seg.Close(nil)

	// エピソードの一覧を DB から取得する
	params := &repository.ListEpisodesParams{
		Limit:    req.Limit,
		Offset:   req.Offset,
		SeasonID: req.SeasonID,
	}
	episodes, err := u.db.Episode.List(ctx, params)
	if err != nil {
		return nil, errcode.New(err)
	}

	//? ---------- 基礎 #2: N+1 の解消 ----------
	// エピソード1件ごとに DB へ聞くと、件数分の往復が発生して遅い。
	// 先に ID を集めておき、作品とシーズンを1回ずつまとめて取得する。

	// ① ID を集める（ここでは DB に聞かない）
	// make の 0 は最初の要素数、len(episodes) は確保しておく容量
	seriesIDs := make([]string, 0, len(episodes))
	seasonIDs := make([]string, 0, len(episodes))
	for i := range episodes {
		seriesIDs = append(seriesIDs, episodes[i].SeriesID)
		// SeasonID はポインタ型で、シーズンがない場合は nil になる。
		// nil に * を付けるとアプリが落ちるので、先に確認する
		if episodes[i].SeasonID != nil {
			seasonIDs = append(seasonIDs, *episodes[i].SeasonID)
		}
	}

	// ② 集めた ID を渡し、まとめて取得する（SQL の IN 句を使う）
	series, err := u.db.Series.BatchGet(ctx, seriesIDs)
	if err != nil {
		return nil, errcode.New(err)
	}
	seasons, err := u.db.Season.BatchGet(ctx, seasonIDs)
	if err != nil {
		return nil, errcode.New(err)
	}

	//? ---------- 基礎 #3: 外部 API の並列化 ----------
	// 広告、再生数、おすすめの取得は、どれも episodeIDs だけで呼べる。
	// 互いの結果を待つ必要がないので、同時に呼ぶ。
	// 待ち時間は「3本の合計」から「一番遅い1本分」に近づく。
	episodeIDs := episodes.IDs()

	// ① 結果を入れる変数を用意する
	// g.Wait() のあとで使うため、g.Go の外で宣言する
	var ads []external.Ad
	var views []external.View
	var recs []external.Recommendation

	// ② 並列に動かす処理のグループを作る
	// gctx は、1本でも失敗するとキャンセルされる。残りの呼び出しも途中で止められる
	g, gctx := errgroup.WithContext(ctx)

	// ③ 3本を同時に始める
	// g.Go は処理の完了を待たずに次の行へ進むので、1つの g.Go に1本ずつ入れる。
	// 代入は := ではなく = を使う（:= だと中だけの変数ができ、外の ads は空のまま）

	// 広告
	g.Go(func() error {
		var err error
		ads, err = u.external.ListAds(gctx, episodeIDs)
		return err
	})

	// 再生数
	g.Go(func() error {
		var err error
		views, err = u.external.ListViews(gctx, episodeIDs)
		return err
	})

	// おすすめ
	g.Go(func() error {
		var err error
		recs, err = u.external.ListRecommendations(gctx, episodeIDs)
		return err
	})

	// ④ 3本とも終わるまで待つ
	// 失敗があれば、最初に起きたエラーが返る
	if err := g.Wait(); err != nil {
		return nil, errcode.New(err)
	}

	//! ⑤ 3つの結果をエピソードにまとめる
	// 3本の結果がすべて必要なので並列にはできない。必ず g.Wait() のあとに実行する
	external.MergeIntoEpisodes(episodes, ads, views, recs)

	//? --- ここまで -----------------------------------------

	// 視聴イベントを外部サービスに送る
	//! レスポンスには使わないので、完了を待たずに裏で送る（非同期）
	// ctx はレスポンスを返すとキャンセルされるため、WithoutCancel で切り離す
	go func() {
		_ = u.external.SendViewEvents(context.WithoutCancel(ctx), episodeIDs)
	}()

	resp := &ListEpisodesResponse{
		Episodes: episodes,
		Series:   series,
		Seasons:  seasons,
	}
	sanitizeListEpisodes(resp)
	return resp, nil
}
