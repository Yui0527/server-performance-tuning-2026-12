package usecase

import (
	"context"
	"fmt"
	"time"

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

	//? キャッシュがあれば返す（#6 キャッシュ）
	// 答えが変わる条件をすべてキーに含める。先頭の名前は、ほかの API のキーと重ならないようにするため
	key := fmt.Sprintf("episodes:%v", req)
	resp := &ListEpisodesResponse{}
	hit, err := u.valkey.Get(ctx, key, resp)
	if err != nil {
		return nil, errcode.New(err)
	}
	if hit {
		return resp, nil
	}

	//? エピソードの一覧を取得
	params := &repository.ListEpisodesParams{
		Limit:    req.Limit,
		Offset:   req.Offset,
		SeasonID: req.SeasonID,
	}
	episodes, err := u.db.Episode.List(ctx, params)
	if err != nil {
		return nil, errcode.New(err)
	}

	//? 作品とシーズンを取得（#2 N+1 の解消）
	// 1件ずつ DB に聞くと件数分の往復が発生するので、ID を集めてまとめて取得する
	seriesIDs := make([]string, 0, len(episodes))
	seasonIDs := make([]string, 0, len(episodes))
	for i := range episodes {
		seriesIDs = append(seriesIDs, episodes[i].SeriesID)
		if episodes[i].SeasonID != nil { // シーズンがないエピソードは nil
			seasonIDs = append(seasonIDs, *episodes[i].SeasonID)
		}
	}

	series, err := u.db.Series.BatchGet(ctx, seriesIDs)
	if err != nil {
		return nil, errcode.New(err)
	}
	seasons, err := u.db.Season.BatchGet(ctx, seasonIDs)
	if err != nil {
		return nil, errcode.New(err)
	}

	//? 広告、再生数、おすすめを取得（#3 並列化）
	// 互いの結果を使わないので同時に呼ぶ。待ち時間は一番遅い1本分になる
	episodeIDs := episodes.IDs()

	var ads []external.Ad
	var views []external.View
	var recs []external.Recommendation

	// gctx は1本でも失敗するとキャンセルされ、残りの呼び出しも止まる
	g, gctx := errgroup.WithContext(ctx)

	g.Go(func() error {
		var err error
		ads, err = u.external.ListAds(gctx, episodeIDs)
		return err
	})
	g.Go(func() error {
		var err error
		views, err = u.external.ListViews(gctx, episodeIDs)
		return err
	})
	g.Go(func() error {
		var err error
		recs, err = u.external.ListRecommendations(gctx, episodeIDs)
		return err
	})

	if err := g.Wait(); err != nil {
		return nil, errcode.New(err)
	}
	//! 3本の結果をすべて使うので、必ず g.Wait() のあとに実行する
	external.MergeIntoEpisodes(episodes, ads, views, recs)

	//? 視聴イベントを送信（#4 非同期化）
	// 結果をレスポンスに使わないので、完了を待たずに裏で送る
	//! ctx はレスポンスを返すとキャンセルされるため、WithoutCancel で切り離す
	go func() {
		_ = u.external.SendViewEvents(context.WithoutCancel(ctx), episodeIDs)
	}()

	//? レスポンスを作成してキャッシュに10秒間保存
	resp = &ListEpisodesResponse{
		Episodes: episodes,
		Series:   series,
		Seasons:  seasons,
	}
	sanitizeListEpisodes(resp)
	u.valkey.Set(ctx, key, resp, time.Second*10)
	return resp, nil
}
